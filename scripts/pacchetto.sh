#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
#
# Confeziona ciò che scripts/build.sh ha prodotto in ../build nel pacchetto che riceve l'utente, per il sistema su
# cui gira. Lo usano le prove locali (scripts/ci-locale.sh) e GitHub (.github/workflows/build.yml).
#
#   macOS    ../build/ReadThisIfYouCanGUI-AppleSilicon.zip   (dentro: «Read This If You Can GUI.app»)
#   Linux    ../build/ReadThisIfYouCanGUI-Linux-x86_64.AppImage
#   Windows  ../build/ReadThisIfYouCanGUI-Windows.zip              (dentro: la cartella con l'exe)
set -euo pipefail
cd "$(dirname "$0")/.."
source scripts/progetto.conf
B=../build
APP="Read This If You Can GUI"

pacchetto_macos() {
  rm -f "$B/$NOME-AppleSilicon.zip"
  # --keepParent obbligatorio: senza, lo zip contiene Contents/ e non l'app
  ditto -c -k --sequesterRsrc --keepParent "$B/$APP.app" "$B/$NOME-AppleSilicon.zip"
  echo "→ $B/$NOME-AppleSilicon.zip"
}

# scarica_fisso <file> <url> <sha256>: scarica una volta e controlla lo SHA-256; un file diverso non si usa mai.
scarica_fisso() {
  local f="$1" url="$2" sha="$3"
  [ -f "$f" ] && [ "$(sha256sum "$f" | cut -d' ' -f1)" = "$sha" ] && return 0
  mkdir -p "$(dirname "$f")"
  curl -fsSL -o "$f.part" "$url"
  if [ "$(sha256sum "$f.part" | cut -d' ' -f1)" != "$sha" ]; then
    rm -f "$f.part"
    echo "!!! $(basename "$f") scaricato con SHA-256 diverso da $sha" >&2
    return 1
  fi
  chmod +x "$f.part"
  mv "$f.part" "$f"
}

pacchetto_linux() {
  # appimagetool e runtime a versione fissa, gli stessi di CentralHub.
  local tool="$HOME/.local/bin/appimagetool-1.9.1-x86_64.AppImage"
  local runtime="$HOME/.local/bin/appimage-runtime-20251108-x86_64"
  scarica_fisso "$tool" \
    https://github.com/AppImage/appimagetool/releases/download/1.9.1/appimagetool-x86_64.AppImage \
    ed4ce84f0d9caff66f50bcca6ff6f35aae54ce8135408b3fa33abfc3cb384eb0
  scarica_fisso "$runtime" \
    https://github.com/AppImage/type2-runtime/releases/download/20251108/runtime-x86_64 \
    2fca8b443c92510f1483a883f60061ad09b46b978b2631c807cd873a47ec260d
  local lavoro A
  lavoro="$(mktemp -d "${TMPDIR:-/tmp}/rtiyc-appimage-XXXXXX")"
  A="$lavoro/$NOME.AppDir"
  mkdir -p "$A/usr/bin" "$A/usr/share/icons/hicolor/512x512/apps"
  cp "$B/$NOME-Linux-amd64/$NOME" "$B/$NOME-Linux-amd64/rtiyc-ocr" "$A/usr/bin/"
  mkdir -p "$A/usr/share"
  cp -R "$B/$NOME-Linux-amd64/rtiyc" "$A/usr/share/rtiyc"
  cp assets/appicon.png "$A/readthisgui.png"
  cp assets/appicon.png "$A/usr/share/icons/hicolor/512x512/apps/readthisgui.png"
  cat > "$A/$NOME.desktop" <<DESKTOP
[Desktop Entry]
Name=$APP
Exec=$NOME
Icon=readthisgui
Type=Application
Categories=Office;Utility;
StartupWMClass=$NOME
DESKTOP
  ln -s "usr/bin/$NOME" "$A/AppRun"
  # --appimage-extract-and-run: i runner non hanno FUSE.
  rm -f "$B/$NOME-Linux-x86_64.AppImage"
  ARCH=x86_64 "$tool" --appimage-extract-and-run --runtime-file "$runtime" "$A" "$B/$NOME-Linux-x86_64.AppImage"
  rm -rf "$lavoro"
  echo "→ $B/$NOME-Linux-x86_64.AppImage"
}

pacchetto_windows() {
  # Git Bash non ha zip: il tar di Windows (bsdtar) sceglie il formato dall'estensione (-a)
  rm -f "$B/$NOME-Windows.zip"
  /c/Windows/System32/tar.exe -a -c -f "$(cygpath -w "$PWD/$B/$NOME-Windows.zip")" \
    -C "$(cygpath -w "$PWD/$B")" "$NOME-Windows"
  echo "→ $B/$NOME-Windows.zip"
}

case "$(uname -s)" in
  Darwin) pacchetto_macos ;;
  Linux) pacchetto_linux ;;
  MINGW*|MSYS*|CYGWIN*) pacchetto_windows ;;
  *) echo "sistema non previsto"; exit 1 ;;
esac
