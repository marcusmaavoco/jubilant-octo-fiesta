#!/usr/bin/env bash
# Builds the trimmed Windows Java runtime in jre/ from Eclipse Temurin 17
# (OpenJDK).
#
#   scripts/make-jre.sh
#
# jlink must be the same version as the jmods it links, so the matching Linux
# Temurin build runs jlink. Both are downloaded once into .cache/ and checked
# against Adoptium's SHA-256 sums. To update: change TEMURIN_VERSION and the
# two sums, from https://adoptium.net/temurin/releases/?version=17
#
# To use another JDK instead: WIN_JDK_ZIP=path/to/windows-jdk.zip and
# JLINK_JDK=path/to/a/same-version/jdk for this machine.
#
# Licence: Temurin is OpenJDK, under the GPLv2 with the Classpath Exception;
# its legal/ notices are part of the jlink output.
set -euo pipefail
cd "$(dirname "$0")/.."

TEMURIN_VERSION=17.0.21.1+2
WIN_SHA256=eafba0944f777abdc74d5aad16049c9b5a1275b6ce99e2939ba9f7f3e6f08c87
LINUX_SHA256=0b0ac5eab6db6abaec68c9913bcddb31321e5da411c45073d520d9c125e6f7b4
TEMURIN_TAG="jdk-${TEMURIN_VERSION}"
TEMURIN_FILE="${TEMURIN_VERSION/+/_}"   # 17.0.21.1_2
TEMURIN_BASE="https://github.com/adoptium/temurin17-binaries/releases/download/${TEMURIN_TAG/+/%2B}"
CACHE=.cache
mkdir -p "$CACHE"

# Modules RuneLite needs: found with jdeps on RuneLite.jar 2.8.1 and the
# client jars, plus ones loaded only at runtime (TLS elliptic curves, the
# Windows certificate store, zip filesystem).
MODULES=java.base,java.desktop,java.management,java.naming,java.net.http,java.sql,jdk.httpserver,jdk.management,jdk.unsupported,jdk.crypto.ec,jdk.crypto.mscapi,jdk.zipfs

# fetch URL FILE SHA256: download into FILE unless it is already there and
# matches.
fetch() {
  if ! echo "$3  $2" | sha256sum -c --status 2>/dev/null; then
    echo "Downloading $(basename "$2")..."
    curl -fL -o "$2.part" "$1"
    echo "$3  $2.part" | sha256sum -c --status || { echo "Checksum mismatch: $1" >&2; exit 1; }
    mv "$2.part" "$2"
  fi
}

if [ -z "${WIN_JDK_ZIP:-}" ]; then
  WIN_JDK_ZIP="$CACHE/OpenJDK17U-jdk_x64_windows_hotspot_${TEMURIN_FILE}.zip"
  fetch "$TEMURIN_BASE/$(basename "$WIN_JDK_ZIP")" "$WIN_JDK_ZIP" "$WIN_SHA256"
fi
if [ -z "${JLINK_JDK:-}" ]; then
  JLINK_JDK="$CACHE/$TEMURIN_TAG"
  if [ ! -x "$JLINK_JDK/bin/jlink" ]; then
    tgz="$CACHE/OpenJDK17U-jdk_x64_linux_hotspot_${TEMURIN_FILE}.tar.gz"
    fetch "$TEMURIN_BASE/$(basename "$tgz")" "$tgz" "$LINUX_SHA256"
    tar -xzf "$tgz" -C "$CACHE"   # unpacks to .cache/jdk-<version>/
    rm "$tgz"
  fi
fi
JLINK_JDK="${JLINK_JDK%/}"

WIN_JDK="$CACHE/windows-jdk"
rm -rf "$WIN_JDK"
mkdir -p "$WIN_JDK"
unzip -q "$WIN_JDK_ZIP" -d "$WIN_JDK"
WIN_HOME="$(dirname "$(ls -d "$WIN_JDK"/*/jmods)")"

version() { tr -d '\r' < "$1/release" | sed -n 's/^JAVA_VERSION="\(.*\)"/\1/p'; }
if [ "$(version "$WIN_HOME")" != "$(version "$JLINK_JDK")" ]; then
  echo "Version mismatch: Windows JDK is $(version "$WIN_HOME"), jlink JDK is $(version "$JLINK_JDK")." >&2
  exit 1
fi

rm -rf jre
"$JLINK_JDK/bin/jlink" \
  --module-path "$WIN_HOME/jmods" \
  --add-modules "$MODULES" \
  --strip-debug --no-header-files --no-man-pages --compress=2 \
  --output jre

rm -rf "$WIN_JDK"

echo "jre/ ready: Java $(version jre), $(du -sh jre | cut -f1)"
