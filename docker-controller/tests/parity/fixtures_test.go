package parity

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

type golden struct {
	ID                string `json:"id"`
	Status            string `json:"status"`
	Model             string `json:"model"`
	Expected          []int  `json:"expected_channels"`
	ExpectedEffective []int  `json:"expected_effective_channels"`
	Evidence          string `json:"evidence"`
}

func TestGoldenFixtureProvenance(t *testing.T) {
	data, err := os.ReadFile("../../testdata/parity/esp32-golden.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixtures []golden
	if err := json.Unmarshal(data, &fixtures); err != nil {
		t.Fatal(err)
	}
	if len(fixtures) < 3 {
		t.Fatalf("expected independent and combined fixtures; got %d", len(fixtures))
	}
	seen := make(map[string]bool)
	for _, fixture := range fixtures {
		if fixture.ID == "" || seen[fixture.ID] {
			t.Fatalf("fixture ID is empty or duplicated: %q", fixture.ID)
		}
		seen[fixture.ID] = true
		if fixture.Status != "source-derived" {
			t.Errorf("%s: unexpected provenance status %q", fixture.ID, fixture.Status)
		}
		if fixture.Model != "k7mini" && fixture.Model != "k7pro" {
			t.Errorf("%s: unsupported fixture model %q", fixture.ID, fixture.Model)
		}
		if len(fixture.Expected) != 6 && len(fixture.ExpectedEffective) != 6 {
			t.Errorf("%s: expected exactly six output channels", fixture.ID)
		}
		if !strings.Contains(fixture.Evidence, "arduino/src/") {
			t.Errorf("%s: missing ESP32 source provenance", fixture.ID)
		}
	}
}
