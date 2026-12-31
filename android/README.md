# Relay for Android

The phone app packed into an APK, plus a service that shows notifications.

The app's pages are in `app/` in the [website repo](https://github.com/Lune-Macro/lune-macro.github.io). Clone it, then:

```sh
./build.sh <website folder> <keystore> <keystore password file>
```

This needs `aapt`, `dalvik-exchange`, `zipalign`, `apksigner`, a JDK, Python 3 and an `android.jar` (set `ANDROID_JAR` if it isn't in the default place). The official signing key isn't in this repo, so an APK you build can't update an official install.

Tests:

```sh
DATA=<website folder>/app/data.js node --test tests/data.test.js
```
