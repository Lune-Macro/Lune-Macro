<p align="center"><img src="build/icon-256.png" width="96" alt="Lune logo"></p>

<h1 align="center">Lune</h1>

<p align="center">A free Bee Swarm Simulator macro for Windows, in active development.<br>
<a href="https://lune-macro.github.io">Website</a> · <a href="https://lune-macro.github.io/docs/">Docs</a> · <a href="https://lune-macro.github.io/changelog/">Changelog</a> · <a href="https://discord.gg/P6Z3xewhE6">Discord</a></p>

---

Lune is a Go + [Wails](https://wails.io) desktop app. It only looks at the screen and presses keys. It never reads or changes Roblox's memory, inspects the Roblox process or injects anything.

## What works today

- **Hive Builder:** 50-slot honeycomb with levels, gifted bees, mutations, beequips and saved hives.
- **Gear Showcase:** loadouts, owned gear and loadout compare.
- **Kill planner:** mobs, bosses, respawn timers, kill targets and a Robo Bear log.
- **Collect planner:** inventory with official item icons, goals, checklists and a crafting planner.
- **Macro:** finds Roblox, reads honey with Windows' built-in OCR, and sends Discord webhook updates with screenshots. Start, pause and stop on global hotkeys.
- **App:** 8 themes plus custom themes, macro profiles, backups, a floating fixed-size window and interface scaling.

**Being built:** gathering, AI token gathering, quests, auto-collect and mob hunting. Their settings are already in the app, and each page says it isn't active yet.

## Download

There's no public release yet. Builds will be published under [Releases](../../releases) and on the [download page](https://lune-macro.github.io/download/).

## Building from source

You need [Go 1.24+](https://go.dev/dl/). No C compiler or Wails CLI is needed.

```sh
./scripts/build.sh
# or, on any OS:
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -tags desktop,production -trimpath -ldflags "-s -w -H windowsgui" -o build/Lune.exe .
```

The app runs on Windows 10/11 (64-bit) with the Microsoft Edge WebView2 runtime.

## Project layout

| Path | What's there |
| --- | --- |
| `main.go`, `app.go`, `*_app.go` | Window setup and the functions the interface calls |
| `internal/engine` | The macro loop: attach to Roblox, read honey, send updates |
| `internal/win` | Windows APIs: window lookup, input, screenshots, hotkeys, app icon |
| `internal/ocr` | Windows OCR (Windows.Media.Ocr) |
| `internal/config` | Settings, defaults and validation |
| `internal/hive`, `internal/gear` | Hive Builder and Gear Showcase storage and catalogs |
| `internal/tracker` | Kill and Collect planner storage |
| `internal/docstore`, `internal/backup` | Profiles, themes and backups |
| `internal/webhook` | Discord webhook messages |
| `frontend/` | The interface (plain HTML, CSS and JavaScript, embedded into the exe) |
| `frontend/data/bss.js` | Mobs, items and blender recipes used by the planners |
| `build/` | App icons and the Windows manifest |
| `tests/ui/` | Browser tests for the interface |

User data is stored in `%APPDATA%\Lune`.

## Tests

```sh
go test ./internal/...                 # Go packages
./tests/ui/serve.sh &                  # serve the interface on :8765
python3 tests/ui/app_test.py           # needs: pip install playwright && playwright install chromium
python3 tests/ui/kill_collect_test.py
```

The browser tests replace the Go backend with `tests/ui/mock.js`, an in-memory stand-in, so they run anywhere.

## Notes

- Item icons in `frontend/icons/items` are Bee Swarm Simulator's own icons, from the BSS wiki's icon files. Bee Swarm Simulator and its art belong to Onett. Lune isn't affiliated with Roblox Corporation or Onett.
- Automating gameplay may be against Roblox's or the game's rules. Use Lune at your own risk.
