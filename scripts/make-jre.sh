#!/usr/bin/env bash
# Builds the trimmed Windows Java runtime in jre/ from Oracle GraalVM for
# JDK 17.0.12, the newest GraalVM 17 Oracle still offers for download.
#
#   scripts/make-jre.sh
#
# jlink must be the same version as the jmods it links, so the matching Linux
# GraalVM build runs jlink. Both are downloaded once into .cache/.
#
# To use another JDK instead: WIN_JDK_ZIP=path/to/windows-jdk.zip and
# JLINK_JDK=path/to/a/same-version/jdk for this machine.
#
# Licence: Oracle GraalVM is under the GraalVM Free Terms and Conditions
# (GFTC), which allow free redistribution and require Oracle's notices to be
# kept: LICENSE.txt and the licence information are copied into jre/.
set -euo pipefail
cd "$(dirname "$0")/.."

GRAAL_VERSION=17.0.12
GRAAL_BASE=https://download.oracle.com/graalvm/17/archive
CACHE=.cache
mkdir -p "$CACHE"

# Modules RuneLite needs: found with jdeps on RuneLite.jar 2.8.1 and the
# client jars, plus ones loaded only at runtime (TLS elliptic curves, the
# Windows certificate store, zip filesystem). The Graal JIT (libgraal) is
# part of java.base in GraalVM and is on by default, so it needs no module.
MODULES=java.base,java.desktop,java.management,java.naming,java.net.http,java.sql,jdk.httpserver,jdk.management,jdk.unsupported,jdk.crypto.ec,jdk.crypto.mscapi,jdk.zipfs

if [ -z "${WIN_JDK_ZIP:-}" ]; then
  WIN_JDK_ZIP="$CACHE/graalvm-jdk-${GRAAL_VERSION}_windows-x64_bin.zip"
  if ! unzip -tq "$WIN_JDK_ZIP" >/dev/null 2>&1; then
    echo "Downloading GraalVM ${GRAAL_VERSION} for Windows..."
    curl -fL -o "$WIN_JDK_ZIP.part" "$GRAAL_BASE/graalvm-jdk-${GRAAL_VERSION}_windows-x64_bin.zip"
    mv "$WIN_JDK_ZIP.part" "$WIN_JDK_ZIP"
  fi
fi
if [ -z "${JLINK_JDK:-}" ]; then
  JLINK_JDK="$(ls -d "$CACHE"/graalvm-jdk-${GRAAL_VERSION}+*/ 2>/dev/null | head -1 || true)"
  if [ ! -x "${JLINK_JDK}bin/jlink" ]; then
    echo "Downloading GraalVM ${GRAAL_VERSION} for Linux (to run jlink)..."
    curl -fL "$GRAAL_BASE/graalvm-jdk-${GRAAL_VERSION}_linux-x64_bin.tar.gz" | tar -xz -C "$CACHE"
    JLINK_JDK="$(ls -d "$CACHE"/graalvm-jdk-${GRAAL_VERSION}+*/ | head -1)"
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

# Keep the vendor's licence and notices with the runtime.
for f in LICENSE.txt GRAALVM-README.md license-information-user-manual.zip; do
  [ -f "$WIN_HOME/$f" ] && cp "$WIN_HOME/$f" jre/
done
rm -rf "$WIN_JDK"

echo "jre/ ready: Java $(version jre), $(du -sh jre | cut -f1)"
