package io.github.lunemacro.phone;

import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.app.Service;
import android.content.Context;
import android.content.Intent;
import android.net.ConnectivityManager;
import android.net.Network;
import android.net.NetworkCapabilities;
import android.net.NetworkRequest;
import android.os.IBinder;
import android.os.PowerManager;
import java.util.HashMap;
import java.util.HashSet;
import java.util.Map;
import java.util.Set;
import org.json.JSONArray;
import org.json.JSONObject;

public final class LinkService extends Service implements Watch.Events {
    static volatile String showing = "";
    private static final String IMPORTANT = "important", UPDATES = "updates", LINK = "link";
    private Store store;
    private NotificationManager nm;
    private PowerManager.WakeLock awake;
    private ConnectivityManager net;
    private ConnectivityManager.NetworkCallback cb;
    private final Map<String, Watch> watches = new HashMap<String, Watch>();
    private final Map<String, String> levels = new HashMap<String, String>();
    private int next = 100;
    private static volatile LinkService live;

    static String status(String room) {
        LinkService s = live;
        Watch w = null;
        if (s != null) synchronized (s.watches) { w = s.watches.get(room); }
        return "{\"watching\":" + (w != null) + ",\"on\":" + (w != null && w.connected) + "}";
    }

    static void sync(Context c) {
        Intent i = new Intent(c, LinkService.class);
        if (new Store(c).watched().length() == 0) { c.stopService(i); return; }
        try { Context.class.getMethod("startForegroundService", Intent.class).invoke(c, i); } catch (Exception e) { android.util.Log.w("Lune", "couldn't start", e); }
    }

    @Override public void onCreate() {
        live = this;
        store = new Store(this);
        nm = (NotificationManager) getSystemService(NOTIFICATION_SERVICE);
        channel(IMPORTANT, "Important", "Errors, disconnects, deaths and finished quests", 4);
        channel(UPDATES, "Every update", "Everything else the macro does", 2);
        channel(LINK, "Connection", "Shown while Relay listens for your PC. You can hide this one.", 1);
        startForeground(1, builder(LINK).setContentTitle("Listening for your PC").setContentIntent(open("")).setOngoing(true).build());
        awake = ((PowerManager) getSystemService(POWER_SERVICE)).newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "lune:link");
        awake.acquire();
        net = (ConnectivityManager) getSystemService(CONNECTIVITY_SERVICE);
        cb = new ConnectivityManager.NetworkCallback() {
            @Override public void onAvailable(Network n) { synchronized (watches) { for (Watch w : watches.values()) if (!w.connected) w.hurry(); } }
        };
        net.registerNetworkCallback(new NetworkRequest.Builder().addCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET).build(), cb);
        new Thread(new Runnable() { @Override public void run() { store.refreshRelay(); } }).start();
    }

    @Override public int onStartCommand(Intent i, int flags, int id) {
        JSONArray pcs = store.watched();
        if (pcs.length() == 0) { stopSelf(); return START_NOT_STICKY; }
        synchronized (watches) {
            Set<String> keep = new HashSet<String>();
            for (int n = 0; n < pcs.length(); n++) try {
                JSONObject pc = pcs.getJSONObject(n);
                String code = pc.getString("code"), room = new Channel(code).room;
                keep.add(room);
                levels.put(room, pc.optString("level"));
                if (!watches.containsKey(room)) { Watch w = new Watch(code, this); watches.put(room, w); w.start(); }
            } catch (Exception e) { android.util.Log.w("Lune", "bad pairing", e); }
            for (String room : new HashSet<String>(watches.keySet())) if (!keep.contains(room)) {
                watches.remove(room).end();
                levels.remove(room);
                store.p.edit().remove("after_" + room).apply();
            }
        }
        return START_STICKY;
    }

    @Override public void onDestroy() {
        live = null;
        synchronized (watches) { for (Watch w : watches.values()) w.end(); watches.clear(); }
        try { net.unregisterNetworkCallback(cb); } catch (Exception ignored) { }
        if (awake.isHeld()) awake.release();
    }

    @Override public IBinder onBind(Intent i) { return null; }

    @Override public String relay() { return store.relay(); }
    @Override public long after(String room) { return store.p.getLong("after_" + room, -1); }
    @Override public void handled(String room, long seq) { store.p.edit().putLong("after_" + room, seq).apply(); }

    @Override public void note(String room, String json) {
        String level;
        synchronized (watches) { level = levels.get(room); }
        if (level == null) return;
        try {
            JSONObject n = new JSONObject(json);
            boolean important = n.optBoolean("important");
            if (!important && !level.equals("all")) return;
            long t = n.optLong("t", System.currentTimeMillis());
            if (System.currentTimeMillis() - t > (important ? 12 : 1) * 3600000L || showing.equals(room)) return;
            String[] parts = n.getString("text").replaceFirst("^\\s*(\\[[^\\]]*\\]\\s*)+", "").split("\n", 2);
            Notification.Builder b = builder(important ? IMPORTANT : UPDATES).setCategory(important && !n.getString("text").contains("Completed: ") ? Notification.CATEGORY_ERROR : Notification.CATEGORY_STATUS).setContentTitle(n.optString("name", "Lune").replace("NatroFork", "Natro") + ": " + parts[0]).setContentIntent(open(room)).setAutoCancel(true).setWhen(t).setShowWhen(true);
            if (parts.length > 1 && !parts[1].trim().isEmpty()) b.setContentText(parts[1].trim()).setStyle(new Notification.BigTextStyle().bigText(parts[1].trim()));
            if (important) nm.notify(next = next >= 120 ? 101 : next + 1, b.build()); else nm.notify(room, 2, b.build());
        } catch (Exception e) { android.util.Log.w("Lune", "bad update", e); }
    }

    static void test(Context c, String name) {
        LinkService s = new LinkService();
        s.attachBaseContext(c);
        s.nm = (NotificationManager) c.getSystemService(NOTIFICATION_SERVICE);
        s.channel(IMPORTANT, "Important", "Errors, disconnects, deaths and finished quests", 4);
        s.nm.notify(3, s.builder(IMPORTANT).setContentTitle(name + ": Test").setContentText("Notifications work.").setAutoCancel(true).setContentIntent(s.open("")).build());
    }

    private void channel(String id, String name, String about, int importance) {
        NotificationChannel ch = new NotificationChannel(id, name, importance);
        ch.setDescription(about);
        if (importance < 2) ch.setShowBadge(false);
        try { NotificationManager.class.getMethod("createNotificationChannel", NotificationChannel.class).invoke(nm, ch); } catch (Exception e) { android.util.Log.w("Lune", "channel", e); }
    }

    private Notification.Builder builder(String channel) {
        Notification.Builder b;
        try { b = Notification.Builder.class.getConstructor(Context.class, String.class).newInstance(this, channel); } catch (Exception e) { b = new Notification.Builder(this); }
        return b.setSmallIcon(R.drawable.ic_note).setColor(0xFFFFA31A);
    }

    private PendingIntent open(String room) {
        Intent i = new Intent(this, MainActivity.class).putExtra("room", room).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK);
        return PendingIntent.getActivity(this, room.hashCode(), i, PendingIntent.FLAG_UPDATE_CURRENT | PendingIntent.FLAG_IMMUTABLE);
    }
}
