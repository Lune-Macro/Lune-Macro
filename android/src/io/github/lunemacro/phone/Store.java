package io.github.lunemacro.phone;

import android.content.Context;
import android.content.SharedPreferences;
import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.net.URL;
import java.nio.charset.StandardCharsets;
import javax.net.ssl.HttpsURLConnection;
import org.json.JSONArray;
import org.json.JSONObject;

final class Store {
    static final String SITE = "https://lune-macro.github.io/app/";
    private final Context c;
    final SharedPreferences p;

    Store(Context c) { this.c = c.getApplicationContext(); p = this.c.getSharedPreferences("lune", Context.MODE_PRIVATE); }

    JSONArray watched() {
        JSONArray out = new JSONArray();
        try {
            JSONArray all = new JSONArray(p.getString("pcs", "[]"));
            for (int i = 0; i < all.length(); i++) if (!all.getJSONObject(i).optString("level", "off").equals("off")) out.put(all.getJSONObject(i));
        } catch (Exception ignored) { }
        return out;
    }

    String relay() {
        String r = p.getString("relay", "");
        if (!r.isEmpty()) return r;
        try { return new JSONObject(new String(asset("app/relay.json"), StandardCharsets.UTF_8)).getString("relay"); } catch (Exception e) { return ""; }
    }

    void refreshRelay() {
        try {
            HttpsURLConnection h = (HttpsURLConnection) new URL(SITE + "relay.json").openConnection();
            h.setConnectTimeout(10000); h.setReadTimeout(10000); h.setInstanceFollowRedirects(false);
            try {
                if (h.getResponseCode() != 200) return;
                String r = new JSONObject(new String(all(h.getInputStream(), 4096), StandardCharsets.UTF_8)).optString("relay");
                if (r.startsWith("wss://")) p.edit().putString("relay", r).apply();
            } finally { h.disconnect(); }
        } catch (Exception ignored) { }
    }

    byte[] asset(String path) throws IOException { InputStream in = c.getAssets().open(path); try { return all(in, 1 << 24); } finally { in.close(); } }

    private static byte[] all(InputStream in, int max) throws IOException {
        ByteArrayOutputStream o = new ByteArrayOutputStream();
        byte[] b = new byte[16384];
        for (int n; (n = in.read(b)) > 0; ) { o.write(b, 0, n); if (o.size() > max) throw new IOException("too big"); }
        return o.toByteArray();
    }
}
