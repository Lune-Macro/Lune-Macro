# Lune phone relay

Passes encrypted messages between Lune and the phone app. It can't read them.

Put it online: run `DEPLOY.bat` (or `npx wrangler deploy`), then put its address, with `wss://` instead
of `https://`, in `app/relay.json` on the website. Lune and the app both read it from there.
