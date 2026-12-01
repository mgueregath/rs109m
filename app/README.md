# RS-109M Configurator (desktop app)

Desktop app (Wails 3: Go backend, Svelte frontend) to configure RS-109M "Net Locator" AIS buoys, both the original
firmware (command header `0x59`) and the newer one (`0x28`). See the [top-level README](../README.md) for the
protocol and for what the app does.

## Layout

| Path | What |
|------|------|
| `internal/rs109/` | configuration block (bit-packed fields), validation and the serial protocol (init, read, write, password) |
| `internal/registry/` | JSON log of configured buoys + CSV export |
| `service.go` | `DeviceService`, the object bound to the frontend: port listing, background jobs, registry calls |
| `main.go` | Wails application and window |
| `frontend/` | Svelte UI (`src/lib/*.svelte`, state in `store.svelte.js`, texts in `i18n.svelte.js`) |
| `cmd/rs109cli/` | single-file command line tool using the same core |

## How a job works

`StartJob` returns immediately and runs in the background, reporting progress with the `job` event
(`waiting → reading → writing → verifying → done | error`). While `waiting`, the service keeps sending the init
sequence (newer header first, then the older one) until the buoy answers: the user only has to power-cycle the buoy.
A write reads the current configuration first and applies **only the fields the user changed** on top of it, writes
it back, reads it again to verify, and logs the result in the registry.

## Develop

```
cd app
wails3 dev            # hot reload
go test ./internal/...
wails3 build          # app/bin/rs109m-app.exe
```

If you change the exported methods or types of `DeviceService`, regenerate the frontend bindings:
`wails3 generate bindings`.

The registry lives in `<user config dir>/rs109m/registry.json` (`%AppData%\rs109m\` on Windows).

## Tests

`go test ./internal/...` covers the field encoding (round trips, bit preservation, validation), the protocol against
a simulated buoy (old firmware, new firmware, silent, `ER`, password protected) and the registry (persistence, CSV).

## License

MIT, see [LICENSE](../LICENSE) and the license section of the [top-level README](../README.md#license).
