import { DurableObject } from "cloudflare:workers";

const MAX_FRAME = 900_000;
const MAX_ITEMS = 200;
const MAX_BYTES = 8_000_000;
const MAX_PHONES = 10;
const IDLE_MS = 7 * 24 * 3600 * 1000;
const enc = new TextEncoder();

async function hex(s) {
  return [...new Uint8Array(await crypto.subtle.digest("SHA-256", enc.encode(s)))].map((b) => b.toString(16).padStart(2, "0")).join("");
}

async function isOwner(req, env) {
  const want = (env.OWNER_HASH || "").trim().toLowerCase();
  const got = (req.headers.get("Authorization") || "").match(/^Bearer ([A-Za-z0-9_-]{32,128})$/)?.[1];
  if (!/^[0-9a-f]{64}$/.test(want) || !got) return false;
  const a = enc.encode(await hex(got)), b = enc.encode(want);
  return a.length === b.length && crypto.subtle.timingSafeEqual(a, b);
}

function denied(req, room, reason) {
  console.warn(JSON.stringify({ event: "natro_host_denied", reason, room: room.slice(0, 6), ip: req.headers.get("CF-Connecting-IP"), country: req.cf?.country, ua: (req.headers.get("User-Agent") || "").slice(0, 80), at: new Date().toISOString() }));
  return new Response("Not found", { status: 404 });
}

export default {
  async fetch(req, env) {
    const url = new URL(req.url);
    if (url.pathname === "/") return new Response("Lune relay is running.");
    const m = url.pathname.match(/^\/r\/([0-9a-f]{32})$/);
    const role = url.searchParams.get("role");
    if (!m || (role !== "host" && role !== "phone")) return new Response("Not found", { status: 404 });
    if (req.headers.get("Upgrade") !== "websocket") return new Response("Expected a WebSocket", { status: 426 });
    let kind = "lune";
    if (role === "host" && url.searchParams.get("kind") === "natro") {
      if (!(await isOwner(req, env))) return denied(req, m[1], req.headers.has("Authorization") ? "bad key" : "no key");
      kind = "natro";
    }
    const fwd = new Request(req);
    fwd.headers.delete("Authorization");
    fwd.headers.set("X-Relay-Kind", kind);
    return env.ROOMS.get(env.ROOMS.idFromName(m[1])).fetch(fwd);
  },
};

export class Room extends DurableObject {
  constructor(ctx, env) {
    super(ctx, env);
    this.sql = ctx.storage.sql;
    ctx.blockConcurrencyWhile(async () => this.tables());
    ctx.setWebSocketAutoResponse(new WebSocketRequestResponsePair("ping", "pong"));
  }

  tables() {
    this.sql.exec("CREATE TABLE IF NOT EXISTS feed (seq INTEGER PRIMARY KEY AUTOINCREMENT, size INTEGER NOT NULL, d TEXT NOT NULL)");
    if (![...this.sql.exec("PRAGMA table_info(feed)")].some((c) => c.name === "s")) this.sql.exec("ALTER TABLE feed ADD COLUMN s TEXT");
    this.sql.exec("CREATE TABLE IF NOT EXISTS kv (k TEXT PRIMARY KEY, v TEXT NOT NULL)");
  }

  async fetch(req) {
    const url = new URL(req.url);
    const role = url.searchParams.get("role");
    const quiet = role === "phone" && url.searchParams.get("quiet") === "1";
    if (role === "phone" && this.ctx.getWebSockets(quiet ? "quiet" : "phone").length >= MAX_PHONES) return new Response("Too many phones", { status: 429 });
    const { 0: client, 1: server } = new WebSocketPair();
    if (role === "host") for (const old of this.ctx.getWebSockets("host")) old.close(4001, "replaced");
    const kind = role === "host" && req.headers.get("X-Relay-Kind") === "natro" ? "natro" : "lune";
    this.ctx.acceptWebSocket(server, role === "host" ? ["host", "kind:" + kind] : [quiet ? "quiet" : role]);
    await this.ctx.storage.setAlarm(Date.now() + IDLE_MS);
    if (role === "host") {
      this.sql.exec("INSERT INTO kv (k, v) VALUES ('kind', ?) ON CONFLICT (k) DO UPDATE SET v = excluded.v", kind);
      this.toPhones({ k: "host", on: true, kind });
      server.send(JSON.stringify({ k: "watch", n: this.ctx.getWebSockets("phone").length }));
    } else if (quiet) {
      server.send(JSON.stringify({ k: "sync", max: this.max() }));
      const after = Number(url.searchParams.get("after") ?? NaN);
      if (after >= 0) for (const r of this.sql.exec("SELECT seq, s FROM feed WHERE seq > ? AND s IS NOT NULL ORDER BY seq", after)) server.send(JSON.stringify({ k: "note", seq: r.seq, d: r.s }));
    } else {
      const after = Math.max(0, Number(url.searchParams.get("after")) || 0);
      server.send(JSON.stringify({ k: "sync", on: this.hosts().length > 0, kind: this.kind(), state: this.state(), max: this.max() }));
      for (const r of this.sql.exec("SELECT seq, d FROM feed WHERE seq > ? ORDER BY seq", after)) server.send(JSON.stringify({ k: "feed", seq: r.seq, d: r.d }));
      server.send(JSON.stringify({ k: "synced" }));
      this.watch();
    }
    return new Response(null, { status: 101, webSocket: client });
  }

  hosts() { return this.ctx.getWebSockets("host").filter((w) => w.readyState === 1); }
  state() { return [...this.sql.exec("SELECT v FROM kv WHERE k = 'state'")][0]?.v ?? null; }
  kind() { return [...this.sql.exec("SELECT v FROM kv WHERE k = 'kind'")][0]?.v === "natro" ? "natro" : "lune"; }

  max() { return this.sql.exec("SELECT COALESCE(MAX(seq), 0) AS n FROM feed").one().n; }

  async webSocketMessage(ws, raw) {
    if (typeof raw !== "string" || raw.length > MAX_FRAME) return ws.close(1009, "too big");
    let m;
    try { m = JSON.parse(raw); } catch { return; }
    if (typeof m?.d !== "string") return;
    const [role] = this.ctx.getTags(ws);
    if (role === "quiet") return;
    if (role === "phone") {
      if (m.k !== "cmd") return;
      const hosts = this.hosts();
      if (!hosts.length) return ws.send(JSON.stringify({ k: "host", on: false }));
      for (const h of hosts) h.send(JSON.stringify({ k: "cmd", d: m.d }));
      return;
    }
    if (m.k === "feed") {
      const { seq } = this.sql.exec("INSERT INTO feed (size, d, s) VALUES (?, ?, ?) RETURNING seq", m.d.length, m.d, typeof m.s === "string" ? m.s : null).one();
      this.trim(seq);
      this.toPhones({ k: "feed", seq, d: m.d });
      if (typeof m.s === "string") this.toPhones({ k: "note", seq, d: m.s }, "quiet");
    } else if (m.k === "state") {
      if (m.keep) this.sql.exec("INSERT INTO kv (k, v) VALUES ('state', ?) ON CONFLICT (k) DO UPDATE SET v = excluded.v", m.d);
      this.toPhones({ k: "state", d: m.d });
    } else if (m.k === "live" || m.k === "res") {
      this.toPhones({ k: m.k, d: m.d });
    }
  }

  trim(seq) {
    this.sql.exec("DELETE FROM feed WHERE seq <= ?", seq - MAX_ITEMS);
    let total = this.sql.exec("SELECT COALESCE(SUM(size), 0) AS n FROM feed").one().n;
    while (total > MAX_BYTES) {
      const old = this.sql.exec("DELETE FROM feed WHERE seq = (SELECT MIN(seq) FROM feed) RETURNING size").one();
      total -= old.size;
    }
  }

  webSocketClose(ws, code) {
    const [role] = this.ctx.getTags(ws);
    try { ws.close(code === 1005 || code === 1006 ? 1000 : code); } catch {}
    this.gone(role, ws);
  }
  webSocketError(ws) { this.gone(this.ctx.getTags(ws)[0], ws); }

  gone(role, ws) {
    if (role === "phone") this.watch(ws);
    else if (role === "host" && !this.hosts().some((h) => h !== ws)) this.toPhones({ k: "host", on: false, kind: this.kind() });
  }

  watch(leaving) {
    const n = this.ctx.getWebSockets("phone").filter((w) => w !== leaving && w.readyState === 1).length;
    for (const h of this.hosts()) h.send(JSON.stringify({ k: "watch", n }));
  }

  toPhones(o, tag = "phone") {
    const s = JSON.stringify(o);
    for (const w of this.ctx.getWebSockets(tag)) { try { w.send(s); } catch {} }
  }

  async alarm() {
    if (this.ctx.getWebSockets().length) return this.ctx.storage.setAlarm(Date.now() + IDLE_MS);
    await this.ctx.storage.deleteAll();
    this.tables();
  }
}
