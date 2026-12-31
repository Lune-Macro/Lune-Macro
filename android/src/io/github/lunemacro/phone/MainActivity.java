package io.github.lunemacro.phone;

import android.app.Activity;
import android.app.NotificationManager;
import android.content.ContentResolver;
import android.content.ContentValues;
import android.content.Intent;
import android.content.pm.PackageManager;
import android.graphics.Color;
import android.net.Uri;
import android.os.Build;
import android.os.Bundle;
import android.os.PowerManager;
import android.provider.MediaStore;
import android.provider.Settings;
import android.view.HapticFeedbackConstants;
import android.view.View;
import android.view.WindowInsets;
import android.webkit.JavascriptInterface;
import android.webkit.PermissionRequest;
import android.webkit.RenderProcessGoneDetail;
import android.webkit.ValueCallback;
import android.webkit.WebChromeClient;
import android.webkit.WebResourceRequest;
import android.webkit.WebResourceResponse;
import android.webkit.WebSettings;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import android.widget.FrameLayout;
import java.io.ByteArrayInputStream;
import java.io.OutputStream;
import java.nio.charset.StandardCharsets;
import java.util.Base64;
import org.json.JSONObject;

public final class MainActivity extends Activity {
    private static final int NOTIFY = 1, CAMERA = 2;
    private static final String HOST = "lune-macro.github.io", POST = "android.permission.POST_NOTIFICATIONS";
    private WebView web;
    private FrameLayout box;
    private Store store;
    private PermissionRequest camera;
    private volatile String insets = "";

    @Override protected void onCreate(Bundle b) {
        super.onCreate(b);
        store = new Store(this);
        web = new WebView(this);
        web.setBackgroundColor(0xFF131010);
        WebSettings s = web.getSettings();
        s.setJavaScriptEnabled(true);
        s.setDomStorageEnabled(true);
        s.setMediaPlaybackRequiresUserGesture(false);
        s.setAllowFileAccess(false);
        s.setAllowContentAccess(false);
        s.setSupportZoom(false);
        s.setBuiltInZoomControls(false);
        s.setUseWideViewPort(true);
        web.addJavascriptInterface(new Bridge(), "LuneAndroid");
        web.setWebViewClient(new Pages());
        web.setWebChromeClient(new WebChromeClient() {
            @Override public void onPermissionRequest(final PermissionRequest r) {
                runOnUiThread(new Runnable() { @Override public void run() {
                    if (r.getResources().length != 1 || !r.getResources()[0].equals(PermissionRequest.RESOURCE_VIDEO_CAPTURE)) { r.deny(); return; }
                    if (checkSelfPermission("android.permission.CAMERA") == PackageManager.PERMISSION_GRANTED) { r.grant(r.getResources()); return; }
                    camera = r;
                    requestPermissions(new String[] {"android.permission.CAMERA"}, CAMERA);
                } });
            }
        });
        box = new FrameLayout(this);
        paint();
        box.addView(web);
        box.setOnApplyWindowInsetsListener(new View.OnApplyWindowInsetsListener() {
            @SuppressWarnings("deprecation") @Override public WindowInsets onApplyWindowInsets(View v, WindowInsets i) {
                int bottom = i.getSystemWindowInsetBottom(), bar = i.getStableInsetBottom();
                boolean typing = bottom > bar + 60 * getResources().getDisplayMetrics().density;
                v.setPadding(i.getSystemWindowInsetLeft(), 0, i.getSystemWindowInsetRight(), typing ? bottom : 0);
                float d = getResources().getDisplayMetrics().density;
                String now = Math.round(i.getSystemWindowInsetTop() / d) + "," + (typing ? 0 : Math.round(bottom / d));
                if (!now.equals(insets)) { insets = now; js("window.luneInsets && luneInsets(" + now + ")"); }
                return i.consumeSystemWindowInsets();
            }
        });
        setContentView(box);
        String room = getIntent().getStringExtra("room");
        web.loadUrl(Store.SITE + (room == null || room.isEmpty() ? "" : "#open=" + room));
        new Thread(new Runnable() { @Override public void run() { store.refreshRelay(); } }).start();
        LinkService.sync(this);
    }

    @Override protected void onNewIntent(Intent i) {
        String room = i.getStringExtra("room");
        if (room != null && room.matches("[0-9a-f]{32}")) js("window.luneOpen && luneOpen('" + room + "')");
    }

    @Override protected void onResume() { super.onResume(); web.onResume(); js("window.lunePerms && lunePerms()"); }
    @Override protected void onPause() { super.onPause(); LinkService.showing = ""; web.onPause(); }
    @Override protected void onDestroy() { LinkService.showing = ""; web.destroy(); super.onDestroy(); }

    @Override public void onBackPressed() {
        web.evaluateJavascript("!!(window.luneBack && luneBack())", new ValueCallback<String>() {
            @Override public void onReceiveValue(String v) { if (!"true".equals(v)) moveTaskToBack(true); }
        });
    }

    @Override public void onRequestPermissionsResult(int code, String[] p, int[] r) {
        boolean ok = r.length > 0 && r[0] == PackageManager.PERMISSION_GRANTED;
        if (code == NOTIFY) js("window.lunePermission && lunePermission(" + ok + ")");
        if (code == CAMERA && camera != null) { if (ok) camera.grant(camera.getResources()); else camera.deny(); camera = null; }
    }

    private void js(final String s) { runOnUiThread(new Runnable() { @Override public void run() { web.evaluateJavascript(s, null); } }); }

    private boolean notifies() {
        if (Build.VERSION.SDK_INT >= 33 && checkSelfPermission(POST) != PackageManager.PERMISSION_GRANTED) return false;
        try { return (Boolean) NotificationManager.class.getMethod("areNotificationsEnabled").invoke(getSystemService(NOTIFICATION_SERVICE)); } catch (Exception e) { return true; }
    }

    @SuppressWarnings("deprecation") private void paint() {
        int bg = store.p.getInt("bg", 0xFF131010);
        box.setBackgroundColor(bg); web.setBackgroundColor(bg);
        getWindow().setStatusBarColor(bg); getWindow().setNavigationBarColor(store.p.getInt("bar", bg));
        box.setSystemUiVisibility(store.p.getBoolean("light", false) ? 0x2000 | 0x10 : 0);
    }

    private final class Bridge {
        @JavascriptInterface public String info() {
            boolean free = ((PowerManager) getSystemService(POWER_SERVICE)).isIgnoringBatteryOptimizations(getPackageName());
            return "{\"notify\":" + notifies() + ",\"battery\":" + free + ",\"version\":\"" + version() + "\"}";
        }
        @JavascriptInterface public void watch(String pcs) { store.p.edit().putString("pcs", pcs).commit(); LinkService.sync(MainActivity.this); }
        @JavascriptInterface public void theme(String bg, boolean light) {
            store.p.edit().putInt("bg", Color.parseColor(bg)).putBoolean("light", light).apply();
            runOnUiThread(new Runnable() { @Override public void run() { paint(); } });
        }
        @JavascriptInterface public void bars(String color) {
            store.p.edit().putInt("bar", Color.parseColor(color)).apply();
            runOnUiThread(new Runnable() { @Override public void run() { paint(); } });
        }
        @JavascriptInterface public String insets() { return insets; }
        @JavascriptInterface public void haptic() {
            runOnUiThread(new Runnable() { @Override public void run() { web.performHapticFeedback(HapticFeedbackConstants.VIRTUAL_KEY); } });
        }
        @JavascriptInterface public String service(String room) { return LinkService.status(room); }
        @JavascriptInterface public void showing(String room) { LinkService.showing = room == null ? "" : room; }
        @JavascriptInterface public void test(String name) { LinkService.test(MainActivity.this, name); }
        @JavascriptInterface public void askNotify() {
            runOnUiThread(new Runnable() { @Override public void run() {
                if (notifies()) js("window.lunePermission && lunePermission(true)");
                else if (Build.VERSION.SDK_INT >= 33) requestPermissions(new String[] {POST}, NOTIFY);
                else js("window.lunePermission && lunePermission(false)");
            } });
        }
        @JavascriptInterface public void askBattery() {
            try { startActivity(new Intent(Settings.ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS, Uri.parse("package:" + getPackageName()))); }
            catch (Exception e) { startActivity(new Intent(Settings.ACTION_IGNORE_BATTERY_OPTIMIZATION_SETTINGS)); }
        }
        @JavascriptInterface public boolean save(String name, String mime, String data) {
            if (Build.VERSION.SDK_INT < 29) return false;
            try {
                ContentValues v = new ContentValues();
                v.put("_display_name", name); v.put("mime_type", mime); v.put("relative_path", "Pictures/Relay");
                ContentResolver r = getContentResolver();
                Uri u = r.insert(MediaStore.Images.Media.EXTERNAL_CONTENT_URI, v);
                OutputStream o = r.openOutputStream(u);
                try { o.write(Base64.getDecoder().decode(data)); } finally { o.close(); }
                return true;
            } catch (Exception e) { return false; }
        }
    }

    private String version() {
        try { return getPackageManager().getPackageInfo(getPackageName(), 0).versionName; } catch (Exception e) { return ""; }
    }

    private final class Pages extends WebViewClient {
        public boolean onRenderProcessGone(WebView w, RenderProcessGoneDetail d) {
            box.removeView(web); web.destroy();
            web = new WebView(MainActivity.this);
            recreate();
            return true;
        }
        @Override public WebResourceResponse shouldInterceptRequest(WebView w, WebResourceRequest q) {
            Uri u = q.getUrl();
            String path = u.getPath() == null ? "" : u.getPath();
            if ("https".equals(u.getScheme()) && HOST.equals(u.getHost()) && !path.contains("..")) {
                if (path.equals("/app/")) path = "/app/index.html";
                try {
                    byte[] b = path.equals("/app/relay.json") ? new JSONObject().put("relay", store.relay()).toString().getBytes(StandardCharsets.UTF_8) : store.asset(path.substring(1));
                    return new WebResourceResponse(type(path), "utf-8", new ByteArrayInputStream(b));
                } catch (Exception ignored) { }
            }
            return new WebResourceResponse("text/plain", "utf-8", 404, "Not found", null, new ByteArrayInputStream(new byte[0]));
        }
        @SuppressWarnings("deprecation") @Override public boolean shouldOverrideUrlLoading(WebView w, String url) {
            if (url.startsWith(Store.SITE)) return false;
            if (url.startsWith("https://")) try { startActivity(new Intent(Intent.ACTION_VIEW, Uri.parse(url))); } catch (Exception ignored) { }
            return true;
        }
    }

    private static String type(String p) {
        if (p.endsWith(".html")) return "text/html";
        if (p.endsWith(".js")) return "text/javascript";
        if (p.endsWith(".css")) return "text/css";
        if (p.endsWith(".json") || p.endsWith(".webmanifest")) return "application/json";
        if (p.endsWith(".woff2")) return "font/woff2";
        return "image/png";
    }
}
