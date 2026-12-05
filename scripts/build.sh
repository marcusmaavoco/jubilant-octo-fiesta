#!/usr/bin/env bash
# Builds dist/jubilant-octo-fiesta.exe with the Java runtime from jre/ embedded.
# Run scripts/make-jre.sh first if jre/ does not exist.
#
#   VERSION=v1.2.3 scripts/build.sh   # version shown in the console header
set -euo pipefail
cd "$(dirname "$0")/.."

NAME=jubilant-octo-fiesta # project code name; keep in step with launcher/name.go
VERSION="${VERSION:-dev}"

[ -f jre/bin/javaw.exe ] || { echo "jre/ is missing: run scripts/make-jre.sh first." >&2; exit 1; }

rm -f launcher/jre.zip
(cd jre && zip -q -9 -r ../launcher/jre.zip .)

cd launcher
go test ./...
# Icon and version info for the .exe: writes rsrc_windows_amd64.syso, which go
# build links in by itself.
go run github.com/tc-hib/go-winres@v0.3.3 simply --arch amd64 \
  --icon ../assets/icon.ico --manifest gui \
  --file-version "${VERSION#v}" --product-version "${VERSION#v}" \
  --file-description "$NAME" --product-name "$NAME" --original-filename "$NAME.exe"
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -tags embedjre \
  -ldflags "-s -w -H windowsgui -X main.version=$VERSION" -o "../dist/$NAME.exe" .
cd ..
(cd dist && sha256sum "$NAME.exe" > "$NAME.exe.sha256")
echo "dist/$NAME.exe ($VERSION): $(du -h "dist/$NAME.exe" | cut -f1)"
