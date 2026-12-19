#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
#
# Verifica i pacchetti di ../build COME LI RICEVE L'UTENTE: li apre in una cartella temporanea e controlla contenuto,
# motore, versione, licenze e (macOS) architettura, bundle id e firma. Con --avvio lancia anche l'app: deve restare
# aperta 8 secondi e, chiusa, non lasciare processi. Lo usano le prove locali (con --avvio) e GitHub (senza: i runner
# Linux non hanno un display). Esce con errore al primo controllo fallito.
#
#   bash scripts/verifica-pacchetto.sh [--avvio]
set -euo pipefail
cd "$(dirname "$0")/.."
source scripts/progetto.conf
B=../build
APP="Read This If You Can GUI"
AVVIO=0
[ "${1:-}" = "--avvio" ] && AVVIO=1
VERSIONE="$(sed -n 's/.*"productVersion": *"\([^"]*\)".*/\1/p' wails.json)"
if [[ "${GITHUB_REF_NAME:-}" == v* ]] && [ "$GITHUB_REF_NAME" != "v$VERSIONE" ]; then
  echo "FALLITO: tag $GITHUB_REF_NAME, versione in wails.json $VERSIONE"; exit 1
fi
U="$(mktemp -d "${TMPDIR:-${TEMP:-/tmp}}/rtiyc-verifica-XXXXXX")"
trap 'rm -rf "$U"' EXIT
# l'app non deve mai leggere né scrivere i dati veri dell'utente durante la prova (su Windows percorsi C:\…)
UW="$U"
case "$(uname -s)" in MINGW*|MSYS*|CYGWIN*) UW="$(cygpath -w "$U")" ;; esac
export "$CONFIG_VAR=$UW/config"
export RTIYC_DATI="$UW/dati"

no() { echo "FALLITO: $*"; exit 1; }
ok() { echo "ok  $*"; }

# licenze <eseguibile> <file in più…>: i testi delle licenze stanno DENTRO il programma (go:embed, internal/licenze).
licenze() {
  local exe="$1" m n=0 base="internal/licenze/testi/raccolta" f
  shift
  for f in LICENSE THIRD-PARTY-LICENSES.md moduli-go/ELENCO.txt moduli-go/go/LICENSE "$@"; do
    grep -aqF "$base/$f" "$exe" || no "nel programma manca la licenza $f"
  done
  for m in $(go version -m "$exe" | awk '$1=="dep"{print $2}'); do
    grep -aqF "$base/moduli-go/$(echo "$m" | tr '/' '_')/" "$exe" || no "nessuna licenza per $m dentro il programma"
    n=$((n + 1))
  done
  ok "licenze dentro il programma ($n moduli)"
}

# dati <cartella>: modello, lessico e contesto dentro l'app, uguali a quelli del pacchetto del motore
dati() {
  local f atteso got
  for f in modello.bin lessico.txt contesto.bin; do
    [ -s "$1/$f" ] || no "manca $f dentro l'app"
    if [ -f "${RTIYC_PACCHETTO:-}/pacchetto.json" ]; then
      atteso="$(sed -n "s/.*\"$f\": *\"\([0-9a-f]\{64\}\)\".*/\1/p" "$RTIYC_PACCHETTO/pacchetto.json")"
      got="$(if command -v sha256sum >/dev/null; then sha256sum < "$1/$f"; else shasum -a 256 < "$1/$f"; fi | cut -d' ' -f1)"
      [ "$got" = "$atteso" ] || no "$f dentro l'app diverso dal pacchetto"
    fi
  done
  ok "modello, lessico e contesto dentro l'app"
}

# motore <rtiyc-ocr>: c'è, è eseguibile e risponde (senza modello stampa come si usa)
motore() {
  [ -x "$1" ] || no "manca il motore rtiyc-ocr"
  local out
  out="$("$1" 2>&1 || true)" # senza argomenti esce con errore dopo aver stampato l'uso
  [[ "$out" == *"uso: rtiyc-ocr"* ]] || no "il motore rtiyc-ocr non risponde: $out"
  ok "motore rtiyc-ocr"
}

# versione_modello <rtiyc-ocr> <cartella dati>: il modello dentro l'app dice la sua versione (quella che la barra in alto
# mostra, «modello rtiyc X.Y.Z»), uguale a quella del pacchetto del motore
versione_modello() {
  local mod="$2/modello.bin" out v atteso=""
  case "$(uname -s)" in MINGW*|MSYS*|CYGWIN*) mod="$(cygpath -w "$mod")" ;; esac
  out="$("$1" --modello "$mod" --info 2>&1)" || no "il motore non legge il modello: $out"
  v="$(echo "$out" | sed -n 's/.*"modello": *"\([^"]*\)".*/\1/p')"
  [ -f "${RTIYC_PACCHETTO:-}/pacchetto.json" ] && atteso="$(sed -n 's/.*"modello": *"\([^"]*\)".*/\1/p' "$RTIYC_PACCHETTO/pacchetto.json")"
  if [ -n "$atteso" ]; then
    [ "$v" = "$atteso" ] || no "versione del modello «$v», attesa «$atteso»"
  else
    [[ "$v" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || no "il modello non ha una versione: $out"
  fi
  ok "modello rtiyc $v"
}

avvia() { # macOS
  "$@" > "$U/avvio.log" 2>&1 &
  local pid=$!
  sleep 8
  kill -0 "$pid" 2>/dev/null || { wait "$pid" || true; no "l'app non resta aperta: $(tail -3 "$U/avvio.log")"; }
  kill "$pid"; wait "$pid" 2>/dev/null || true
  sleep 1
  if pgrep -f "$U" >/dev/null; then pgrep -af "$U"; pkill -f "$U" || true; no "processi rimasti dopo la chiusura"; fi
  ok "avvio: aperta dopo 8 s, nessun processo rimasto"
}

avvia_linux() {
  rm -f "$U/sessione"
  setsid bash -c 'echo $$ > "$0/sessione"; exec "$@"' "$U" "$@" > "$U/avvio.log" 2>&1 &
  local pid=$! s n vivi
  sleep 8
  s="$(cat "$U/sessione" 2>/dev/null)" || no "l'app non è partita: $(tail -3 "$U/avvio.log")"
  pgrep -s "$s" >/dev/null || { wait "$pid" || true; no "l'app non resta aperta: $(tail -3 "$U/avvio.log")"; }
  n="$(pgrep -cs "$s")"
  pkill -TERM -s "$s" || true
  for _ in 1 2 3 4 5 6 7 8 9 10; do pgrep -s "$s" >/dev/null || break; sleep 1; done
  if vivi="$(pgrep -as "$s")"; then echo "$vivi"; pkill -KILL -s "$s" || true; no "processi rimasti 10 s dopo la chiusura"; fi
  wait "$pid" 2>/dev/null || true
  ok "avvio: aperta dopo 8 s, chiusa, nessun processo rimasto ($n nella sessione)"
}

verifica_macos() {
  local A p got
  ditto -x -k "$B/$NOME-AppleSilicon.zip" "$U/mac"
  A="$U/mac/$APP.app"
  [ -d "$A" ] || no "$NOME-AppleSilicon.zip non contiene «$APP.app» al primo livello"
  p="$A/Contents/Info.plist"
  for f in "$A/Contents/MacOS/$NOME" "$A/Contents/MacOS/rtiyc-ocr"; do
    got="$(lipo -archs "$f")"
    [ "$got" = arm64 ] || no "$(basename "$f") è $got, atteso arm64"
  done
  got="$(/usr/libexec/PlistBuddy -c 'Print :CFBundleIdentifier' "$p")"
  [ "$got" = com.trismegisto.readthisgui.arm64 ] || no "bundle id $got"
  got="$(/usr/libexec/PlistBuddy -c 'Print :CFBundleName' "$p")"
  [ "$got" = "$APP" ] || no "nome $got, atteso $APP"
  got="$(/usr/libexec/PlistBuddy -c 'Print :CFBundleShortVersionString' "$p")"
  [ "$got" = "$VERSIONE" ] || no "versione $got, attesa $VERSIONE"
  [ -s "$A/Contents/Resources/iconfile.icns" ] || no "manca l'icona"
  codesign --verify --deep --strict "$A" || no "firma"
  ok "arm64, bundle id, nome, versione $VERSIONE, icona, firma"
  motore "$A/Contents/MacOS/rtiyc-ocr"
  dati "$A/Contents/Resources/rtiyc"
  versione_modello "$A/Contents/MacOS/rtiyc-ocr" "$A/Contents/Resources/rtiyc"
  licenze "$A/Contents/MacOS/$NOME"
  [ "$AVVIO" = 1 ] && avvia "$A/Contents/MacOS/$NOME"
  return 0
}

verifica_linux() {
  local img="$U/$NOME-Linux-x86_64.AppImage" R f
  cp "$B/$NOME-Linux-x86_64.AppImage" "$img"
  chmod +x "$img"
  (cd "$U" && "$img" --appimage-extract >/dev/null) || no "AppImage non estraibile"
  R="$U/squashfs-root"
  for f in "usr/bin/$NOME" usr/bin/rtiyc-ocr readthisgui.png "$NOME.desktop" usr/share/icons/hicolor/512x512/apps/readthisgui.png; do
    [ -s "$R/$f" ] || no "manca $f nell'AppImage"
  done
  grep -qx "Name=$APP" "$R/$NOME.desktop" || no "nome sbagliato nel .desktop"
  ok "eseguibile, motore, icona, .desktop"
  motore "$R/usr/bin/rtiyc-ocr"
  dati "$R/usr/share/rtiyc"
  versione_modello "$R/usr/bin/rtiyc-ocr" "$R/usr/share/rtiyc"
  licenze "$R/usr/bin/$NOME" licenses/appimage-runtime.txt
  if ldd "$R/usr/bin/$NOME" | grep 'not found'; then no "librerie mancanti"; fi
  ok "librerie"
  [ "$AVVIO" = 1 ] && avvia_linux "$img" --appimage-extract-and-run
  return 0
}

# Windows: aperta 8 s, poi chiusa come la chiude l'utente (WM_CLOSE alla finestra); poi nessun processo del suo albero
# (figli WebView2 e motore compresi) deve restare vivo. Come CentralHub.
avvia_windows() {
  local r
  cat > "$U/avvio.ps1" <<'PS1'
param([string]$exe)
$p = Start-Process $exe -PassThru
Start-Sleep 8
if ($p.HasExited) { "uscita con codice $($p.ExitCode)"; exit }
$tutti = Get-CimInstance Win32_Process
$albero = @($p.Id); $i = 0
while ($i -lt $albero.Count) {
  $albero += @($tutti | Where-Object { $_.ParentProcessId -eq $albero[$i] } | ForEach-Object { $_.ProcessId })
  $i++
}
$p.Refresh()
if (-not $p.CloseMainWindow()) { Stop-Process -Id $p.Id; "nessuna finestra da chiudere"; exit }
if (-not $p.WaitForExit(10000)) { Stop-Process -Id $p.Id; "non si chiude entro 10 s"; exit }
Start-Sleep 3
$vivi = @($albero | Where-Object { Get-Process -Id $_ -ErrorAction SilentlyContinue })
if ($vivi.Count) { "processi rimasti: $($vivi -join ' ')"; $vivi | ForEach-Object { Stop-Process -Id $_ -ErrorAction SilentlyContinue }; exit }
"ok $($albero.Count)"
PS1
  r="$(powershell -NoProfile -ExecutionPolicy Bypass -File "$(cygpath -w "$U/avvio.ps1")" "$(cygpath -w "$1")" | tr -d '\r')"
  [[ "$r" == "ok "* ]] || no "avvio: $r"
  ok "avvio: aperta dopo 8 s, chiusa dalla finestra, nessun processo rimasto (${r#ok } nell'albero)"
}

verifica_windows() {
  local W="$U/$NOME-Windows" v
  # il runner di GitHub (Windows) non ha più unzip: ripiego su PowerShell
  if command -v unzip >/dev/null; then unzip -q "$B/$NOME-Windows.zip" -d "$U" || no "zip non leggibile"
  else powershell -NoProfile -Command "Expand-Archive -LiteralPath '$(cygpath -w "$B/$NOME-Windows.zip")' -DestinationPath '$(cygpath -w "$U")' -Force" || no "zip non leggibile"; fi
  [ -s "$W/$NOME.exe" ] || no "manca $NOME.exe nello zip"
  # Wails scrive le stringhe di versione con lingua 0000: si leggono i campi numerici (PROBLEMI-NOTI.md §28)
  v="$(powershell -NoProfile -Command "\$v=[Diagnostics.FileVersionInfo]::GetVersionInfo('$(cygpath -w "$W/$NOME.exe")'); '{0}.{1}.{2}' -f \$v.FileMajorPart,\$v.FileMinorPart,\$v.FileBuildPart" | tr -d '\r')"
  [ "$v" = "$VERSIONE" ] || no "versione dell'exe $v, attesa $VERSIONE"
  ok "exe, versione $v"
  motore "$W/rtiyc-ocr.exe"
  dati "$W/rtiyc"
  versione_modello "$W/rtiyc-ocr.exe" "$W/rtiyc"
  licenze "$W/$NOME.exe"
  [ "$AVVIO" = 1 ] && avvia_windows "$W/$NOME.exe"
  return 0
}

case "$(uname -s)" in
  Darwin) verifica_macos ;;
  Linux) verifica_linux ;;
  MINGW*|MSYS*|CYGWIN*) verifica_windows ;;
  *) echo "sistema non previsto"; exit 1 ;;
esac
echo "OK: pacchetto verificato come lo riceve l'utente (versione $VERSIONE)"
