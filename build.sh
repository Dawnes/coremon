#!/bin/sh
# Builds, signs and packages one release track: ./build.sh agent|master|receiver <version>

set -eu
cd "$(dirname "$0")"

TRACK="${1:-}"
VERSION="${2:-}"
ARCHES="${ARCHES:-amd64 arm64}"
REPO="${COREMON_REPO:-}"
case "$TRACK" in agent|master|receiver) ;; *) echo "usage: $0 agent|master|receiver VERSION" >&2; exit 2 ;; esac
echo "$VERSION" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+$' || { echo "version must be X.Y.Z" >&2; exit 2; }

rm -rf dist
mkdir -p dist/release dist/assets

BUILD_DATE="$(date -u +%Y-%m-%d)"
gobuild() { # goarch pkg dst
  CGO_ENABLED=0 GOOS=linux GOARCH="$1" go build -trimpath -ldflags "-s -w -X main.version=$VERSION -X main.buildDate=$BUILD_DATE" -o "$3" "$2"
}

echo "Running tests..."
go vet ./...
go test ./...

if [ "$TRACK" = agent ]; then KIND=core; BIN=coremon-agent; PKG=./cmd/coremon-agent
elif [ "$TRACK" = receiver ]; then KIND=receiver; BIN=coremon-receiver.exe; PKG=./cmd/coremon-receiver
else KIND=master; BIN=coremon-master; PKG=./cmd/coremon-master; fi

go build -o dist/coremon-sign ./cmd/coremon-sign
if [ -z "${COREMON_SIGNING_KEY:-}" ] && [ ! -f keys/signing.key ]; then
  [ -z "${CI:-}" ] || { echo "COREMON_SIGNING_KEY is not set" >&2; exit 1; }
  echo "Creating local signing key in keys/ ..."
  dist/coremon-sign keygen -key keys/signing.key -pub keys/signing.pub
fi

if [ "$TRACK" = receiver ]; then
  # Windows 11 x64 only; -H windowsgui: no console window. The release key
  # is built in: the Receiver only installs updates signed with it.
  PLATS=windows-amd64
  RKEY="$(dist/coremon-sign pubkey -key keys/signing.key)"
  echo "Building $BIN $VERSION windows/amd64 ..."
  CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-H windowsgui -s -w -X main.version=$VERSION -X main.releaseKey=$RKEY" \
    -o "dist/release/$KIND/$VERSION/windows-amd64/$BIN" "$PKG"
else
  PLATS=""
  for A in $ARCHES; do
    echo "Building $BIN $VERSION linux/$A ..."
    gobuild "$A" "$PKG" "dist/release/$KIND/$VERSION/linux-$A/$BIN"
    PLATS="$PLATS linux-$A"
  done
fi

dist/coremon-sign release -key keys/signing.key -dir dist/release

for P in $PLATS; do
  STEM="${BIN%.exe}"; EXT="${BIN#$STEM}"
  cp "dist/release/$KIND/$VERSION/$P/$BIN" "dist/assets/$STEM-$VERSION-$P$EXT"
  cp "dist/release/$KIND/$VERSION/$P/$BIN.sig" "dist/assets/$STEM-$VERSION-$P$EXT.sig"
done

if [ "$TRACK" = master ]; then
  NAME="coremon-master-$VERSION"
  PK="dist/$NAME"
  mkdir -p "$PK/release"
  cp -R dist/release/master "$PK/release/"
  cp dist/release/signing.pub "$PK/release/"
  cp deploy/coremon-master.service deploy/coremon-master-update.service deploy/coremon-master-update.path "$PK/"
  subst() { sed -e "s|@REPO@|$REPO|g" -e "s|@VERSION@|$VERSION|g" -e "s|@SHA256@|$2|g" deploy/install-master.sh > "$1"; }
  subst "$PK/install-master.sh" ""
  tar -C dist -czf "dist/assets/$NAME.tar.gz" "$NAME"
  SHA="$(sha256sum "dist/assets/$NAME.tar.gz" | cut -d' ' -f1)"
  subst dist/assets/install-master.sh "$SHA"
fi

(cd dist/assets && sha256sum $(ls | grep -v '\.sig$') > SHA256SUMS)
echo
echo "Release assets ready in dist/assets:"
ls -l dist/assets
