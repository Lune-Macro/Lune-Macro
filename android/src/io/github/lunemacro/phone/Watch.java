package io.github.lunemacro.phone;

import java.net.SocketTimeoutException;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

final class Watch extends Thread {
    interface Events {
        String relay();
        long after(String room);
        void handled(String room, long seq);
        void note(String room, String json);
    }

    private static final Pattern K = Pattern.compile("\"k\":\"(\\w+)\""), SEQ = Pattern.compile("\"(?:seq|max)\":(\\d+)"), D = Pattern.compile("\"d\":\"([^\"]*)\"");
    private final Channel ch;
    private final Events on;
    private final Object bell = new Object();
    private volatile Ws ws;
    private volatile boolean stopped;
    private boolean rung;
    volatile boolean connected;

    Watch(String code, Events on) throws Exception {
        super("lune-watch");
        setDaemon(true);
        ch = new Channel(code);
        this.on = on;
    }

    String room() { return ch.room; }

    void hurry() { synchronized (bell) { rung = true; bell.notifyAll(); } }

    void end() { stopped = true; Ws w = ws; if (w != null) w.close(); hurry(); }

    @Override public void run() {
        long wait = 2000;
        while (!stopped) {
            long began = System.currentTimeMillis();
            try { connect(); } catch (Exception ignored) { }
            connected = false;
            Ws w = ws; ws = null;
            if (w != null) w.close();
            if (System.currentTimeMillis() - began > 60000) wait = 2000;
            synchronized (bell) {
                if (!stopped && !rung) try { bell.wait(wait); } catch (InterruptedException ignored) { }
                if (rung) { rung = false; wait = 2000; } else wait = Math.min(wait * 2, 5 * 60000);
            }
        }
    }

    private void connect() throws Exception {
        long after = on.after(ch.room);
        Ws w = new Ws(on.relay().replaceAll("/+$", "") + "/r/" + ch.room + "?role=phone&quiet=1" + (after >= 0 ? "&after=" + after : ""));
        ws = w;
        if (stopped) { w.close(); return; }
        connected = true;
        while (!stopped) {
            String m;
            try { m = w.read(55000); } catch (SocketTimeoutException e) {
                w.send("ping");
                m = w.read(20000);
            }
            if (m.equals("pong")) continue;
            String k = first(K, m), s = first(SEQ, m);
            long seq = s.isEmpty() ? -1 : Long.parseLong(s);
            if (k.equals("sync")) {
                if (after < 0 || seq < after) on.handled(ch.room, seq);
            } else if (k.equals("note")) {
                on.handled(ch.room, seq);
                String json;
                try { json = ch.open("note", first(D, m)); } catch (Exception e) { continue; }
                on.note(ch.room, json);
            }
        }
    }

    private static String first(Pattern p, String s) { Matcher m = p.matcher(s); return m.find() ? m.group(1) : ""; }
}
