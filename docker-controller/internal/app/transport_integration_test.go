package app

import (
	"net"
	"strconv"
	"testing"
	"time"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/contracts"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/domain"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/transport"
	"github.com/bitbarista/k7-led-controller/docker-controller/tests/simulator"
)

func TestApplicationReconcilesThroughProductionTransportAndRecovers(t *testing.T) {
	events := make(chan []byte, 32)
	sim, err := simulator.Start(simulator.Options{
		Script:        []simulator.Mode{simulator.DisconnectMidBody},
		Mode:          simulator.Success,
		AutoMode:      true,
		Name:          "K7Pro",
		Schedule:      simulatorSchedule(),
		RequestEvents: events,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer sim.Close()
	host, portText, err := net.SplitHostPort(sim.Addr())
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(portText)
	if err != nil {
		t.Fatal(err)
	}
	lamp, err := transport.New(transport.Config{
		Host: host, Port: port, ConnectTimeout: 250 * time.Millisecond,
		ReadTimeout: 500 * time.Millisecond, WriteTimeout: 250 * time.Millisecond,
		RetryAttempts: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	snapshot := knownSnapshot()
	snapshot.Config.Model = domain.ModelPro
	app := newTestApplication(t, &testStore{snap: snapshot, exists: true}, lamp)
	if err := app.Start(); err != nil {
		t.Fatal(err)
	}
	defer stopTestApp(t, app)

	deadline := time.Now().Add(8 * time.Second)
	observedDisconnect := false
	for time.Now().Before(deadline) {
		status := app.ControllerStatus()
		if status.Lamp.Connection == contracts.ConnectionDisconnected {
			observedDisconnect = true
		}
		if status.Lamp.Connection == contracts.ConnectionConnected && status.Output.LastAttempted != nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	status := app.ControllerStatus()
	if !observedDisconnect {
		t.Fatal("application did not expose the simulated connection loss")
	}
	if status.Lamp.Connection != contracts.ConnectionConnected || status.Output.LastAttempted == nil {
		t.Fatalf("application did not recover and reconcile through production transport: %+v", status)
	}
	if status.Lamp.Acknowledgements || status.Output.LastAcknowledged != nil || !status.Output.Unknown {
		t.Fatalf("transport write was overstated as lamp acknowledgement: %+v", status)
	}

	readSeen, manualSeen, persistentScheduleSeen := false, false, false
	eventsDeadline := time.NewTimer(2 * time.Second)
	defer eventsDeadline.Stop()
	for !manualSeen {
		select {
		case request := <-events:
			if len(request) >= 5 && request[0] == 0xaa && request[1] == 0xa5 {
				switch [2]byte{request[2], request[3]} {
				case [2]byte{0x10, 0x08}:
					readSeen = true
				case [2]byte{0x10, 0x05}:
					manualSeen = true
				case [2]byte{0x10, 0x07}:
					persistentScheduleSeen = true
				}
			}
		case <-eventsDeadline.C:
			t.Fatalf("simulator did not observe scheduled output: read=%t manual=%t", readSeen, manualSeen)
		}
	}
	for {
		select {
		case request := <-events:
			if len(request) >= 5 && request[0] == 0xaa && request[1] == 0xa5 && request[2] == 0x10 && request[3] == 0x07 {
				persistentScheduleSeen = true
			}
		default:
			if !readSeen || !manualSeen {
				t.Fatalf("simulator saw unexpected application commands: read=%t manual=%t", readSeen, manualSeen)
			}
			if persistentScheduleSeen {
				t.Fatal("application sent persistent ALL_SET during routine reconciliation")
			}
			return
		}
	}
}

func simulatorSchedule() [][8]byte {
	rows := make([][8]byte, domain.ScheduleRows)
	for hour := range rows {
		rows[hour] = [8]byte{byte(hour), 0, 10, 20, 30, 0, 0, 0}
	}
	return rows
}
