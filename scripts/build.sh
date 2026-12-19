#!/bin/bash
# SPDX-License-Identifier: MIT
# Compila Read This If You Can GUI per il sistema su cui gira. Lo usano le prove locali (scripts/ci-locale.sh) e
# GitHub (.github/workflows/build.yml): un solo modo di compilare.
#
#   macOS    ../build/Read This If You Can GUI.app            (solo Apple Silicon)
#              Contents/MacOS/ReadThisIfYouCanGUI   interfaccia (Go + Wails)
#              Contents/MacOS/rtiyc-ocr             motore OCR (Rust, repository read-this-if-you-can)
#   Linux    ../build/ReadThisIfYouCanGUI-Linux-amd64/ReadThisIfYouCanGUI e rtiyc-ocr
#   Windows  ../build/ReadThisIfYouCanGUI-Windows/ReadThisIfYouCanGUI.exe e rtiyc-ocr.exe
#
# Il motore si compila dal suo sorgente: RTIYC_SORGENTE (lo calcola scripts/progetto.conf: il read-this-if-you-can
# accanto). Modello, lessico e contesto stanno DENTRO l'app (macOS Contents/Resources/rtiyc, Linux usr/share/rtiyc,
# Windows la cartella rtiyc accanto all'exe):
# vengono dal pacchetto del motore, RTIYC_PACCHETTO (scripts/progetto.conf), controllati con le loro impronte.
# Il pacchetto da pubblicare (zip, AppImage) lo fa scripts/pacchetto.sh.
# Wails pretende una build/ nel sorgente: si crea al volo da assets/ e si toglie sempre a fine script.
# I file compilati di Rust stanno fuori dal sorgente (CARGO_TARGET_DIR).
set -euo pipefail
cd "$(dirname "$0")/.."
source scripts/progetto.conf

export GOTOOLCHAIN=local
WAILS_VERSION="v2.17.1"
export PATH="$HOME/.local/wails-${WAILS_VERSION}/bin:$HOME/.local/go/bin:$HOME/.cargo/bin:${GOPATH:-$HOME/go}/bin:$PATH"
case "$(uname -s)" in
  Darwin) export CARGO_TARGET_DIR="${CARGO_TARGET_DIR:-$HOME/Library/Caches/rtiyc-cargo/app}" ;;
  # cargo è un programma Windows: vuole un percorso C:/…, non /c/…
  MINGW*|MSYS*|CYGWIN*) export CARGO_TARGET_DIR="${CARGO_TARGET_DIR:-$(cygpath -m "${LOCALAPPDATA:-$HOME}")/rtiyc-cargo/app}" ;;
  *) export CARGO_TARGET_DIR="${CARGO_TARGET_DIR:-${XDG_CACHE_HOME:-$HOME/.cache}/rtiyc-cargo/app}" ;;
esac
[ -n "$RTIYC_SORGENTE" ] && [ -f "$RTIYC_SORGENTE/Cargo.toml" ] \
  || { echo "sorgente del motore non trovato: clonare Read-This-If-You-Can accanto o impostare RTIYC_SORGENTE"; exit 1; }
command -v cargo >/dev/null || { echo "Rust (cargo) non trovato: https://rustup.rs"; exit 1; }
[ -n "$RTIYC_PACCHETTO" ] && [ -f "$RTIYC_PACCHETTO/pacchetto.json" ] \
  || { echo "pacchetto del motore non trovato (modello e lessico): impostare RTIYC_PACCHETTO"; exit 1; }

APP="Read This If You Can GUI"
OUT_DIR="../build"
mkdir -p "$OUT_DIR"

# Le licenze raccolte si tolgono a fine script solo se le ha create questo script (ci-locale.sh le prepara per tutto il giro).
LIC_GIA=0; [ -d internal/licenze/testi/raccolta ] && LIC_GIA=1
cleanup() {
  rm -rf build frontend/wailsjs
  [ "$LIC_GIA" = 1 ] || rm -rf internal/licenze/testi/raccolta
}
trap cleanup EXIT

motore() { # <RUSTFLAGS>
  echo "▸ motore (Rust, $RTIYC_SORGENTE)"
  (cd "$RTIYC_SORGENTE" && RUSTFLAGS="$1" cargo build --release --quiet --bin rtiyc-ocr)
}

sha() { if command -v sha256sum >/dev/null; then sha256sum "$1"; else shasum -a 256 "$1"; fi | cut -d' ' -f1; }

# dati_motore <cartella>: modello, lessico e contesto del pacchetto, scompattati e controllati con pacchetto.json
dati_motore() {
  echo "▸ modello e lessico (dal pacchetto $RTIYC_PACCHETTO)"
  mkdir -p "$1"
  local f atteso
  for f in modello.bin lessico.txt contesto.bin; do
    gzip -dc "$RTIYC_PACCHETTO/$f.gz" > "$1/$f"
    atteso="$(sed -n "s/.*\"$f\": *\"\([0-9a-f]\{64\}\)\".*/\1/p" "$RTIYC_PACCHETTO/pacchetto.json")"
    [ -n "$atteso" ] && [ "$(sha "$1/$f")" = "$atteso" ] || { echo "!!! $f del pacchetto non corrisponde a pacchetto.json"; exit 1; }
  done
}

echo "▸ licenze (dentro il programma)"
[ "$LIC_GIA" = 1 ] || bash scripts/raccogli-licenze.sh internal/licenze/testi/raccolta >/dev/null
RTIYC_LICENZE_OBBLIGATORIE=1 go test ./internal/licenze/ >/dev/null

rm -rf build
mkdir -p build
cp -R assets/. build/

build_mac() {
  motore "-C target-cpu=apple-m1"
  echo "▸ interfaccia (Wails, darwin/arm64)"
  wails build -platform darwin/arm64 -skipbindings -s >/dev/null
  local dest="$OUT_DIR/$APP.app"
  rm -rf "$dest"
  cp -R "build/bin/$NOME.app" "$dest"
  cp "$CARGO_TARGET_DIR/release/rtiyc-ocr" "$dest/Contents/MacOS/rtiyc-ocr"
  dati_motore "$dest/Contents/Resources/rtiyc"
  local plist="$dest/Contents/Info.plist"
  /usr/libexec/PlistBuddy -c "Set :CFBundleIdentifier com.trismegisto.readthisgui.arm64" "$plist"
  /usr/libexec/PlistBuddy -c "Set :CFBundleName $APP" "$plist"
  /usr/libexec/PlistBuddy -c "Set :LSMinimumSystemVersion 13.0" "$plist"
  # modificare l'Info.plist invalida la firma di Wails: si rifirma, sennò macOS dice che l'app è danneggiata
  codesign --force --deep --sign - "$dest" 2>/dev/null
  codesign --verify --deep "$dest"
  echo "✓ $dest"
}

# Linux: Wails usa cgo e WebKitGTK (libgtk-3-dev, libwebkit2gtk-4.1-dev; tag webkit2_41, PROBLEMI-NOTI.md §1).
# Il motore per x86-64 di base: gira su ogni processore a 64 bit.
build_linux() {
  motore ""
  echo "▸ interfaccia (Wails, linux/amd64)"
  wails build -platform linux/amd64 -tags webkit2_41 -skipbindings -s >/dev/null
  local dest="$OUT_DIR/$NOME-Linux-amd64"
  rm -rf "$dest"; mkdir -p "$dest"
  cp "build/bin/$NOME" "$dest/$NOME"
  cp "$CARGO_TARGET_DIR/release/rtiyc-ocr" "$dest/rtiyc-ocr"
  dati_motore "$dest/rtiyc"
  echo "✓ $dest"
}

# Windows: exe senza cgo (go-webview2 non ne ha bisogno), come CentralHub; motore e dati nella stessa cartella.
build_windows() {
  motore ""
  echo "▸ interfaccia (Wails, windows/amd64)"
  CGO_ENABLED=0 wails build -platform windows/amd64 -skipbindings -s >/dev/null
  local dest="$OUT_DIR/$NOME-Windows"
  rm -rf "$dest"; mkdir -p "$dest"
  cp "build/bin/$NOME.exe" "$dest/$NOME.exe"
  cp "$CARGO_TARGET_DIR/release/rtiyc-ocr.exe" "$dest/rtiyc-ocr.exe"
  dati_motore "$dest/rtiyc"
  echo "✓ $dest"
}

case "$(uname -s)" in
  Darwin) build_mac ;;
  Linux) build_linux ;;
  MINGW*|MSYS*|CYGWIN*) build_windows ;;
  *) echo "sistema non previsto"; exit 1 ;;
esac
