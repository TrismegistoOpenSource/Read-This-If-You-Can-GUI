# Changelog

## [0.3.0] - 2026-12-31

### Added
- **Three languages**: Italian, English and Spanish, with a switch at the top. Native dialogs and the Mac menu follow the choice.
- **Light and dark theme**: the app follows the system until you press the theme button.
- **Error details**: an error message can be copied with one button.

### Changed
- **New look**: files on the left, text on the right, main actions at the bottom. New coral `Rt` icon.
- **Correction** is now a switch above the text.
- **Mac window**: no separate title bar.
- **Engine**: built with Go 1.27.3.

### Fixed
- **macOS**: clearing the list with unsaved corrections now asks for confirmation; before, the question never appeared and the button did nothing.

### Upgrade notes
- macOS 13 or later is now required.

[0.3.0]: https://github.com/TrismegistoOpenSource/Read-This-If-You-Can-GUI/compare/v0.2.1...v0.3.0
## [0.2.1] - 2026-12-10

### Changed
- **Version label**: the header of the app now shows 0.2.1.
- **Engine package**: the build takes model and lexicon from the public engine repository, without any access token.

### Fixed
- **Windows package check**: opening the Windows zip works also when `unzip` is missing (falls back to PowerShell `Expand-Archive`).

[0.2.1]: https://github.com/TrismegistoOpenSource/Read-This-If-You-Can-GUI/releases/tag/v0.2.1
