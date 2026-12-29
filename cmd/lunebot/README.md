# Lune server bot

The bot for the Lune Discord server. It's separate from Lune itself (Lune's own bot, in
Settings → Notifications → Discord bot, controls your macro; this one helps people in the server).

## Commands

- `/download`: the newest Lune, with its download link and SHA-256
- `/changelog [version]`: what changed (default: the newest version)
- `/faq <topic>`: quick answers (installing, setup, quests, webhook, Discord bot, honey, Roblox not found, crashes, safety, Mac)
- `/links`: website, docs, changelog and source code
- `/help`

It also posts in an announcement channel whenever a new version goes up on the website. It reads
`https://lune-macro.github.io/releases.json`, which the site build writes.

## Running it

1. At https://discord.com/developers/applications make an application, open **Bot**, click
   **Reset Token** and copy it.
2. Invite it: **OAuth2 → URL Generator**, tick `bot` and `applications.commands`, and under bot
   permissions tick **Send Messages** and **Embed Links**. Open the link and pick the server.
3. Run `LuneBot.exe` once. It makes `lunebot.json` next to itself; put the token in it, plus:
   - `announce_channel`: the channel ID for new-version posts (leave empty for none)
   - `guild`: the server ID, so the commands show up instantly (empty = everywhere, can take a while)
   - `check_minutes`: how often to check the website for a new version (default 10)
4. Run it again and keep it running. It logs to `lunebot.log`.

On the first start it remembers the current version without announcing it, so only versions
released after that get posted.

Build: `GOOS=windows go build -o LuneBot.exe ./cmd/lunebot` (any OS works: `go build ./cmd/lunebot`).
