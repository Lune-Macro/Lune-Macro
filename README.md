<p align="center"><img src="build/icon-256.png" width="96" alt="Lune logo"></p>

<h1 align="center">Lune</h1>

<p align="center">A free Bee Swarm Simulator macro for Windows, in active development.<br>
<a href="https://lune-macro.github.io">Website</a> · <a href="https://lune-macro.github.io/docs/">Docs</a> · <a href="https://lune-macro.github.io/changelog/">Changelog</a> · <a href="https://discord.gg/P6Z3xewhE6">Discord</a></p>

---

Lune is a Go + [Wails](https://wails.io) desktop app. It only looks at the screen and presses keys. It never reads or changes Roblox's memory, inspects the Roblox process or injects anything.

## Credits and license

Lune's gathering uses [Natro Macro](https://github.com/NatroTeam/NatroMacro)'s field paths, gather patterns, field defaults and screen-reading images (Copyright © Natro Team, GPL-3.0). Lune runs Natro's path and pattern files unchanged with its own interpreter. See `internal/natro/data/NOTICE.md`. Quests are ported from Natro's quest code (quest tables, quest-giver paths, hand-in dialog) and from the OCR Spirit Bear quest mode in Jaxman's Natro fork.

Because of that, Lune is released under the **GNU General Public License v3.0** (see `LICENSE`). Bee Swarm Simulator's art (the bee and item icons) belongs to Onett and isn't covered by that license.

## What works today

- **Hive Builder:** 50-slot honeycomb with levels, gifted bees, mutations, beequips and saved hives.
- **Gear Showcase:** loadouts, owned gear and loadout compare.
- **Kill planner:** mobs, bosses, respawn timers, kill targets and a Robo Bear log.
- **Collect planner:** inventory with official item icons, goals, checklists and a crafting planner.
- **Gathering (new, being tested):** resets to your hive, travels to up to 3 fields in turn with Natro's paths (walk or cannon), places your sprinkler, gathers with any of Natro's 12 patterns until the time or backpack limit, then walks back or resets and makes honey.
- **Macro:** finds Roblox, reads honey with Windows' built-in OCR, and sends Discord webhook updates with screenshots. Start, pause and stop on global hotkeys.
- **App:** 8 themes plus custom themes, macro profiles, backups, a floating fixed-size window and interface scaling.
- **Phone:** pair [Relay](https://lune-macro.github.io/relay/), the Android app, with a QR code to see updates and start, pause or stop Lune. Messages are encrypted between your PC and your phone.
- **Quests (new, being tested):** reads your quest log with Windows OCR for Spirit, Polar, Black, Brown, Riley, Bucko and Honey Bee, hands in and picks up quests, and gathers the fields they need. Kills, items and tokens are listed for you.

**Being built:** AI token gathering, quest kills and items, auto-collect and mob hunting. Their settings are already in the app, and each page says it isn't active yet. Gathering doesn't yet detect haste buffs (walks are timed from your base move speed, like Natro's legacy mode), death, or the honey balloon.

## Download

The newest build is on the [download page](https://lune-macro.github.io/download/). It's an early test build, a work in progress. Report problems in the [Discord](https://discord.gg/P6Z3xewhE6).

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
| `internal/engine` | The macro: reset, travel, sprinkler, gather, convert, honey updates |
| `internal/ahk` | Interpreter for Natro's AutoHotkey path and pattern files |
| `internal/quests` | Quest givers, Natro's quest tables, goal reading and which field to gather |
| `internal/natro` | Natro's paths, patterns, field defaults and screen images (GPL-3.0) |
| `internal/vision` | Finding reference images on screen, reading the backpack bar |
| `internal/win` | Windows APIs: window lookup, input, screenshots, hotkeys, app icon |
| `internal/ocr` | Windows OCR (Windows.Media.Ocr) |
| `internal/config` | Settings, defaults and validation |
| `internal/hive`, `internal/gear` | Hive Builder and Gear Showcase storage and catalogs |
| `internal/tracker` | Kill and Collect planner storage |
| `internal/docstore`, `internal/backup` | Profiles, themes and backups |
| `internal/webhook` | Discord webhook messages |
| `internal/phone` | Pairing, encryption and the connection to the phone app |
| `android/` | Relay, the Android app |
| `relay/` | The Cloudflare Worker that passes encrypted messages between PC and phone |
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
