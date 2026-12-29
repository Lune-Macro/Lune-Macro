# Lune Helper

The community bot for the Lune Discord server. It's completely separate from **Lune Remote**
(Lune's own bot in Settings → Notifications → Discord bot, which controls your macro). This one
runs the server: help, moderation, logs, automod, suggestions, bug reports and announcements.

## Setting it up

1. **Make the application.** At https://discord.com/developers/applications make an application,
   open **Bot**, click **Reset Token** and copy the token. Keep it private: never paste it in chat.
2. **Turn on the intents** on the same **Bot** page: **Server Members Intent** and
   **Message Content Intent**. Without them the bot stops at startup and says which one is missing.
3. **Invite it.** **OAuth2 → URL Generator**: tick `bot` and `applications.commands`, then these
   bot permissions: View Channels, Send Messages, Send Messages in Threads, Create Public Threads,
   Embed Links, Attach Files, Read Message History, Add Reactions, Manage Messages, Manage Threads,
   Manage Channels, Manage Roles, Kick Members, Ban Members, Moderate Members, View Audit Log.
   Open the link and pick the server. Then drag the bot's role **above** the roles it should manage
   (Discord won't let a bot act on anyone whose top role is higher than its own).
4. **Give it the token.** Either set the `LUNEHELPER_TOKEN` environment variable, or run
   `LuneHelper.exe` once: it creates `lunehelper.json` next to itself. Put the token in it:
   ```json
   { "token": "…", "data_dir": "", "announce_channel": "" }
   ```
   `data_dir` is where the database, backups and log go (empty = next to the exe).
   `announce_channel` is an optional fallback channel for new-version posts.
5. **Run it** with `run-lunehelper.bat`, which restarts it if it ever stops.
6. In Discord, run **/setup** (Administrator). It walks through channels (help, logs, staff,
   suggestions, bug reports, welcome, announcements), roles and features page by page.

## What's in it

| Area | Commands |
|---|---|
| Lune | `/lune` (info, version, status, changelog, updates, requirements, download, guide), `/docs` (searches the documentation), `/report` (bug reports: version, OS, screenshot; staff statuses Received → Investigating → Confirmed → Fixed → Closed), `/bugs`, `/download`, `/changelog`, `/updates`, new-version announcements |
| Help | automatic "go to #help" replies (see below), `/faq`, `/helpguide`, `/resolve`, `/helpdetect` |
| Moderation | `/warn` `/warnings` `/clearwarnings` `/timeout` `/untimeout` `/kick` `/ban` (optional duration) `/unban` `/purge` `/slowmode` `/lock` `/unlock` `/nickname` `/role` `/massrole` `/modlogs` `/modstats` `/case` `/note` |
| Automod | `/automod` (spam, duplicates, mass mentions, invites, links, phishing, banned words, caps, emoji, repeated characters, new accounts, raid mode), `/regex` |
| Security | `/security`: anti-nuke limits for channel/role deletion, channel creation, bans, kicks and webhooks; kicks bots added by untrusted members, undoes dangerous permissions and roles they hand out; trusted members and roles; strip roles, kick, ban or log only. Off until turned on. |
| Info | `/avatar` `/banner` `/userinfo` `/serverinfo` `/roleinfo` `/roles` `/channelinfo` `/botinfo` `/emoji` `/translate` `/ping`; right-click a member → Apps → Avatar / User info / Banner; right-click a message → Apps → Translate to English |
| Community | `/help` `/links` `/invite` `/poll` `/remindme` `/reminders` `/countdown` `/define` `/choose` `/roll` `/afk` `/feedback` `/suggest` `/rank` `/leaderboard` `/giveaway` `/voice` `/membercount` `/serverstats` `/topcommands` |
| Automation | `/customcommand` (your own commands with variables, embeds, aliases, role/channel limits, cooldowns), `/autoresponder` (contains/exact/starts/regex, embeds, channel limits, cooldowns), `/schedule` (once, hourly, daily, weekly), `/reactionrole`, `/rolepanel` (buttons), `/counter` (channels showing live counts, member milestones), `/levels` (XP, level-up messages, reward roles), `/welcome` (welcome/leave messages, auto roles, verify button, account age) |
| Server | `/announce` (types: release, patch notes, maintenance, known issue, notice; preview and schedule), `/announcements`, starboard (in `/config general`), logs for messages, members, moderation, channels, roles, voice, security and the bot itself |
| Config | `/settings` (dashboard with quick switches), `/setup` (step by step), `/config` (show, reset, export, import) `/prefix` `/alias` `/permissions` `/cooldown` |

Every command also works as a message with the prefix (`,` by default, change it with `/prefix`) or by mentioning the bot (forms like `/report` still need the slash version):
`@Lune av @someone`, `,warnings @someone`, `,role robmyblox bee expert`, `,lock general`.
People can be named by mention, username, display name, nickname or ID (or by replying to their message);
roles by mention, name or ID; channels by mention, name or ID. If a name matches more than one, the bot
shows a menu to pick from instead of guessing.

Staff commands need **Moderate Members** (or a staff role set in /setup); config needs
**Administrator** or **Manage Server**. Kicks, bans, purges, mass role changes and resets ask for a confirmation.

**Permissions used by the newer features:** temporary voice needs Manage Channels and Move Members,
`/nickname` needs Manage Nicknames, `/emoji add` needs Manage Expressions, and security's webhook
cleanup needs Manage Webhooks. Giving the bot Administrator covers all of them.

**Translation** uses MyMemory's free service (no key): about 5,000 characters a day for the bot's IP.

## Help detection

Once a help channel is picked in `/setup`, the bot notices people asking for help with Lune in
normal chat and replies with a pointer to it. It only ever replies: it never makes posts, threads,
tickets or channels.

- About 1,400 built-in phrases in eight categories (general help, Lune not working, installing,
  errors and crashes, macro problems, settings, updates, indirect questions), each with its own answer.
- Reads messages the way people type them: typos (`hepl`, `crashng`), slang (`plz`, `any1`, `ion know`,
  `ts isnt working`), missing apostrophes, repeated letters, extra words in between.
- Context: vague messages ("it closes immediately", "can someone help") only count when they mention
  Lune, or the same person just did. It stays quiet for "help me choose a username", "this game needs
  help", "nvm fixed it", "lune is great", jokes, the same message twice, and people staff are already helping.
- `/helpdetect`: `status`, `test`, `settings` (on/off, cooldowns, answer staff), `sensitivity`
  (low/normal/high), `add` / `edit` / `remove` / `restore` phrases (yours add to the built-in ones),
  `phrases`, `category` on/off, `response` (per-category answers with `{help}` `{user}` `{download}`),
  `ignore`, `stats`, `reset`.

## Notes

- Settings are per server and stored in `lunehelper.db`; a backup is made daily into `backups/`
  (the last 7 are kept).
- New Lune versions are read from `https://lune-macro.github.io/releases.json` (written by the site
  build) and posted to each server's announcements channel. On the first run it only remembers the
  current version, so only later releases are posted.
- Regex rules use Go's RE2 engine, which can't hang on "catastrophic" patterns; patterns are also
  size-limited and checked before they're saved.
- `/lune` and `/docs` read `releases.json` and `docs.json` from the website, so updating the site
  (changelog, requirements, status, a maintenance `notice`, docs) updates the bot too.

## Building and testing

```
GOOS=windows go build -ldflags "-s -w" -o LuneHelper.exe ./cmd/lunehelper
go test ./cmd/lunehelper
```

The tests check every command against Discord's limits, the help detector, automod, regex rules,
the database, and run moderation, aliases, setup, suggestions, polls, reminders and logs end to end
against a fake Discord API.
