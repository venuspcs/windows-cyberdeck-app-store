#!/bin/sh
# Builds Windows Cyberdeck App Store from Linux. Output goes to dist/.
set -eu
# Go 1.27.5 fixes the standard-library issues GO-2026-6859, -7038, -7049, -7051 and -7052.
export GOTOOLCHAIN=go1.27.5
cd "$(dirname "$0")"
V="$(tr -d ' \r\n' < VERSION)"
printf '%s\n' "$V" > src/VERSION
cmp -s VERSION src/VERSION
rm -rf dist
mkdir -p dist/stage

echo "== tests =="
(cd src && WCAS_NO_FEED_REFRESH=1 go vet ./... && WCAS_NO_FEED_REFRESH=1 go test -count=1 ./...)

echo "== windows resources =="
GOWINRES="$(command -v go-winres || echo "$HOME/go/bin/go-winres")"
(cd src && "$GOWINRES" make --in winres/winres.json --arch amd64,arm64 --out rsrc)

echo "== windows builds =="
for A in amd64 arm64; do
  case $A in amd64) TAG=x64 ;; *) TAG=arm64 ;; esac
  (cd src && CGO_ENABLED=0 GOOS=windows GOARCH=$A go build -trimpath -ldflags "-H windowsgui -s -w" -o "../dist/stage/CyberdeckAppStoreWindows-$TAG.exe" .)
  P="dist/stage/windows-cyberdeck-app-store-$V-portable-$TAG"
  mkdir -p "$P"
  cp "dist/stage/CyberdeckAppStoreWindows-$TAG.exe" "$P/CyberdeckAppStoreWindows.exe"
  cp packaging/README-PORTABLE.txt "$P/README.txt"
  cp LICENSE "$P/LICENSE.txt"
  (cd dist/stage && python3 -m zipfile -c "../windows-cyberdeck-app-store-$V-portable-$TAG.zip" "windows-cyberdeck-app-store-$V-portable-$TAG")
done

echo "== msi (x64) =="
sed -e "s|@VERSION@|$V|g" -e "s|@ICON@|$PWD/packaging/app.ico|" \
    -e "s|@EXE@|$PWD/dist/stage/CyberdeckAppStoreWindows-x64.exe|" \
    -e "s|@README@|$PWD/README.md|" -e "s|@LICENSE@|$PWD/LICENSE|" \
    packaging/wcas.wxs.in > dist/stage/wcas.wxs
wixl -a x64 -o "dist/windows-cyberdeck-app-store-$V-x64.msi" dist/stage/wcas.wxs

echo "== source =="
S="dist/stage/windows-cyberdeck-app-store-$V-source"
mkdir -p "$S"
cp -r VERSION README.md LICENSE build.sh src packaging "$S/"; mkdir -p "$S/tools"; cp tools/shots.mjs "$S/tools/" 2>/dev/null || true
(cd dist/stage && python3 -m zipfile -c "../windows-cyberdeck-app-store-$V-source.zip" "windows-cyberdeck-app-store-$V-source")

cp dist/stage/CyberdeckAppStoreWindows-x64.exe dist/CyberdeckAppStoreWindows-$V-x64.exe
cp dist/stage/CyberdeckAppStoreWindows-arm64.exe dist/CyberdeckAppStoreWindows-$V-arm64.exe
rm -rf dist/stage
(cd dist && sha256sum * > SHA256SUMS)
ls -la dist
cat dist/SHA256SUMS
