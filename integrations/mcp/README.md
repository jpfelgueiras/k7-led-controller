# K7 controller MCP server

A local MCP client launches this executable over stdio. It uses the
[Docker controller HTTPS API](../../docs/docker-controller/interface-contracts.md).
Only the controller communicates with the lamp and handles recovery. There are
no tools for arbitrary requests, physical reads, publishing schedules,
Manual mode or starting/stopping ramps.

## Install

From the repository root with Go 1.25 or newer, run

```sh
cd integrations/mcp
mkdir -p "$HOME/.local/bin"
go build -o "$HOME/.local/bin/k7-mcp" .
install -d -m 700 "$HOME/.config/k7"
```

Use a secret manager or a private editor to put the controller login
password on one line in `~/.config/k7/password`. Set permissions with
`chmod 600 "$HOME/.config/k7/password"`. Keep it outside the repository,
client configuration, command line and logs. A trailing newline is removed.
Restart the server after changing credentials. The password has controller
privileges even in read-only mode. Only allow trusted processes to read it.

In a stdio client such as Claude Desktop, merge this into the client configuration,
substitute absolute paths and the externally visible controller origin, then
restart the client.

```json
{
  "mcpServers": {
    "k7": {
      "command": "/Users/alex/.local/bin/k7-mcp",
      "env": {
        "K7_ORIGIN": "https://controller.example.net:8443",
        "K7_PASSWORD_FILE": "/Users/alex/.config/k7/password",
        "K7_CA_FILE": "/Users/alex/.config/k7/controller-ca.pem"
      }
    }
  }
}
```

Omit `K7_CA_FILE` for system trust. Otherwise supply a trusted PEM CA bundle
for the controller. Hostname checks stay enabled. Use HTTPS with no URL path
or embedded credentials. Redirects are refused. Login uses the same Origin,
and changes use the session cookie and CSRF token from login. A read that
returns HTTP 401 gets one fresh login and one retry.

## Ask the controller

After MCP initialization, use `tools/list` to discover schemas. Example
`tools/call` requests follow, one JSON-RPC message per line.

```jsonl
{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"controller_status","arguments":{}}}
{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"configured_schedule","arguments":{}}}
{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"ramp_status","arguments":{}}}
{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"master_brightness","arguments":{}}}
{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"capabilities","arguments":{}}}
```

- For “When did the lamp last communicate?”, use `lamp.last_exchange_at`.
  An absent timestamp means no successful exchange is recorded. A reachable
  controller can report `lamp.connection` as `disconnected`. A controller
  request failure leaves lamp connectivity unknown. Keep `lamp.last_command`,
  `lamp.last_attempt_at`, `output.desired` and `output.last_attempted` distinct.
  The current API cannot confirm physical output (`output.unknown` is true).
- For today's configuration, `configured_schedule` reads the saved repeating
  daily base from `/api/state`. Each of 24 rows contains hour, minute and six
  channel percentages in wire order. The shift in minutes is separate. When
  `schedule_known` is false, rows are omitted. Effects, temporary native rows
  and actual physical output can differ from this base.
- `ramp_status` reports managed activity and `native_auto` independently.
  Check optional UTC `temporary_hour` and `pending_hour` (including midnight),
  attempts, stopping, recovery_pending and conflict before interpreting changes.
- `capabilities` lists controller features. MCP permissions are determined by
  the tools actually listed.

## Reef daylight and lunar timing

These four read-only tools use the Docker controller API from v0.1.0-rc.4.
Each takes an empty arguments object. They work with master writes disabled.

| Ask | Tool | What to check |
|---|---|---|
| Which reef and alignment am I using? | `reef_daylight` | Site, coordinates, reef and aquarium time zones, local noon in minutes after midnight, manual shift, daylight limit and dose compensation. The older fixed shift and reef daylight are mutually exclusive. |
| When is sunset today and how does December compare with June? | `daylight_preview` | Today and the 21st of each month in January–December order. Durations are minutes. Dose is a relative percentage of the saved curve. Check `fallback`, `limited`, `capped` and `enabled` before interpreting the preview. |
| Is astronomical timing enabled and is Lunar active right now? | `lunar_status` | Compare `enabled`, `stopped` and `active`. Check `astronomical`, approximate tracking, elevation scaling, phase, illumination, intensity cap, daytime cutoff and dark period. |
| When will moonlight run tonight? | `lunar_calendar` | Read tonight and the next morning together in aquarium time. Each of 30 dates includes mapped rise and set, midday phase, potential windows, darkness and peak lunar percent. An empty window list means no scheduled moonlight. |

The daylight preview submits the saved reef and daylight fields to
`POST /api/reef/preview` with session and CSRF protection. This calculation
does not save settings or send lamp commands. With an untrusted clock,
the preview omits today and returns a reference year. Lunar status omits
current activity and phase. The calendar requires a trusted clock, a known
schedule and astronomical timing selected.

The calendar describes potential lunar contributions. Check the stop override
and auto-schedule separately. Darkness suppresses only lunar light. Other
lighting, overrides and connectivity can affect physical output.

## Optional master change

Add `"K7_ALLOW_MASTER": "1"` to the server's environment and restart the
client to expose the write tool. Only an integer from 0 through 200 is
accepted. For example, to persist 85 via POST /api/master, send

```json
{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"set_master_brightness","arguments":{"value":85}}}
```

Success reports the saved value. Managed output may change, and lamp
application remains unverified. A rejected request is reported as an error.
A timeout after submission, server failure or unexpected success response
can leave persistence uncertain. The server never retries a write. Disable
client retries too, and inspect `master_brightness` and `controller_status`
before deciding whether to submit another change.

## Test locally

Run `go vet ./...` and `go test -race ./...` in this directory. The tests
launch a stdio subprocess against a loopback HTTPS simulation with temporary
credentials. No controller, VM or lamp is required.
