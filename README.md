<h1 align="center">Read This If You Can GUI</h1>

<p align="center"><strong>A small desktop app that reads text from images and scanned PDFs, and saves searchable PDFs.</strong></p>

<p align="center">
  Works on many files at once, fully offline, with the OCR engine
  <a href="https://github.com/TrismegistoOpenSource/Read-This-If-You-Can">read-this-if-you-can</a> written from scratch in Rust.<br>
  macOS (Apple Silicon), Linux and Windows.
</p>

<p align="center">
  <a href="LICENSE"><img alt="License: MIT" src="https://img.shields.io/badge/License-MIT-yellow.svg?style=flat-square"></a>
  <img alt="Go and Wails" src="https://img.shields.io/badge/Go%20%2B%20Wails-v2.17.1-00ADD8?style=flat-square">
  <img alt="Platforms" src="https://img.shields.io/badge/macOS%20%C2%B7%20Linux%20%C2%B7%20Windows-lightgrey?style=flat-square">
</p>

<p align="center">
  <a href="#features">Features</a> ·
  <a href="#under-the-hood">Under the hood</a> ·
  <a href="#quick-start">Quick start</a> ·
  <a href="#download">Download</a> ·
  <a href="#license">License</a>
</p>

<img src="docs/images/window.jpg" width="100%" alt="Read This If You Can GUI window">
<p align="center"><sub>A file read, English interface, dark theme.</sub></p>

## Features

| | |
|---|---|
| **Many files at once** | Drop images and PDFs; they are read one after the other in a queue. |
| **Searchable PDF** | A PDF is saved again with its original pages, colors included, and the recognized text hidden underneath. |
| **Your choice for images** | Save the searchable PDF, the text (`.txt`), or both. The image is never recompressed or turned to grayscale. |
| **Read, copy, correct** | The recognized text opens in a window: copy it or fix it by hand, then save again what you had exported. |
| **Never overwrites** | The original file is never written over. |
| **Three languages, two themes** | Italian, English and Spanish; light and dark. |

The footer shows the version of the model in use (for example "model rtiyc 0.1.0"); it is stored inside the model file.

## Under the hood

- **Go + [Wails](https://wails.io):** one native app per system; the engine is the `rtiyc-ocr` program, bundled inside.
- **Model included:** model, lexicon and context of the corrector are inside the app (about 330 MB), taken from the engine package at build time.
- **Own PDF code:** reads page images and writes the searchable PDF (`internal/pdf/`). The reader does not decode JBIG2, CCITT or JPEG 2000 images.
- **Licenses in the app:** a window lists every third-party component (`internal/licenze/`, `licenses/`).

| Path | What |
|---|---|
| `app.go`, `motore.go` | file queue and dialogue with `rtiyc-ocr --continuo` (one start per file) |
| `internal/pdf/` | page reading and searchable PDF writing |
| `frontend/ui/` | the interface (HTML, CSS and JavaScript, no build step) |

## Quick start

Needs Go, Wails v2.17.1 and Rust (on Linux also `libgtk-3-dev` and `libwebkit2gtk-4.1-dev`; on Windows Git Bash). Clone the two repositories **side by side**:

```bash
git clone https://github.com/TrismegistoOpenSource/Read-This-If-You-Can.git
git clone https://github.com/TrismegistoOpenSource/Read-This-If-You-Can-GUI.git
cd Read-This-If-You-Can-GUI && bash scripts/build.sh
```

The script builds the engine from the repository next to it (or from `RTIYC_SORGENTE`), takes model and lexicon from the engine package (`RTIYC_PACCHETTO=<folder with pacchetto.json>`), builds the interface and puts everything in `../build/`. The distributable package (zip for macOS and Windows, AppImage for Linux) comes from:

```bash
bash scripts/pacchetto.sh
```

Tests: `go test ./...`; the test with the real engine runs only with `RTIYC_MOTORE=<path to rtiyc-ocr>`.

## Download

Latest version: **[Releases](https://github.com/TrismegistoOpenSource/Read-This-If-You-Can-GUI/releases/latest)**.

| System | File |
|---|---|
| macOS (Apple Silicon) | `ReadThisIfYouCanGUI-AppleSilicon.zip` |
| Linux (x86_64) | `ReadThisIfYouCanGUI-Linux-x86_64.AppImage` |
| Windows | `ReadThisIfYouCanGUI-Windows.zip` |

Verify the file before opening it: `shasum -a 256 -c SHA256SUMS.txt` (macOS and Linux) or `Get-FileHash <file> -Algorithm SHA256` (Windows). `SHA256SUMS.txt` is signed (`SHA256SUMS.txt.sig`).

## License

Code: [MIT](LICENSE). Third-party components and data: [THIRD-PARTY-LICENSES.md](THIRD-PARTY-LICENSES.md).
