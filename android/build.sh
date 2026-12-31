#!/bin/sh
set -e
cd "$(dirname "$0")"
SITE=$1 KEY=$2 PASS=$3 SDK=${ANDROID_JAR:-/usr/lib/android-sdk/platforms/android-23/android.jar}
V=$(cat VERSION) CODE=$(cat VERSION_CODE)
rm -rf build && mkdir -p build/gen build/cls build/stub build/apk/assets
cp -r "$SITE"/app build/apk/assets/app && rm build/apk/assets/app/sw.js build/apk/assets/app/manifest.webmanifest build/apk/assets/app/img/icon-512.png
aapt package -f -m -0 arsc -J build/gen -M AndroidManifest.xml -S res -I "$SDK" --min-sdk-version 26 --target-sdk-version 35 --version-code "$CODE" --version-name "$V" -F build/base.apk -A build/apk/assets
javac -nowarn --release 8 -cp "$SDK" -d build/stub stubs/android/*/*.java 2>&1 | grep -v "^Picked\|^warning\|^[0-9]* warning" || true
javac -Xlint:-options --release 8 -encoding UTF-8 -cp "build/stub:$SDK" -d build/cls build/gen/io/github/lunemacro/phone/R.java src/io/github/lunemacro/phone/*.java
dalvik-exchange --dex --min-sdk-version=26 --output=build/classes.dex build/cls
(cd build && zip -q base.apk classes.dex)
python3 patch_manifest.py build/base.apk build/patched.apk
zipalign -f 4 build/patched.apk build/aligned.apk
apksigner sign --ks "$KEY" --ks-pass "file:$PASS" --min-sdk-version 26 --out build/relay.apk build/aligned.apk
apksigner verify --min-sdk-version 26 build/relay.apk && ls -l build/relay.apk
