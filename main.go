// SPDX-License-Identifier: MIT

// Read This If You Can GUI: piccola interfaccia di prova per il motore OCR read-this-if-you-can.
// A sinistra i file (PDF e immagini) con ▶ ■ ⤓; a destra il testo letto, numerato e correggibile.
package main

import (
	"embed"
	"io/fs"
	"log"
	"runtime"
	"strings"

	"readthisgui/internal/licenze"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/menu"
	"github.com/wailsapp/wails/v2/pkg/menu/keys"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
	wr "github.com/wailsapp/wails/v2/pkg/runtime"
)

const versione = "0.3.0"

//go:embed all:frontend/ui
var assets embed.FS

// I testi delle licenze (raccolti a ogni build in internal/licenze/testi/raccolta) viaggiano dentro l'eseguibile.
//
//go:embed all:internal/licenze/testi
var testiLicenze embed.FS

// usaLicenzeIncorporate passa al pacchetto licenze i testi incorporati (percorso → testo).
func usaLicenzeIncorporate() {
	m := map[string]string{}
	_ = fs.WalkDir(testiLicenze, "internal/licenze", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if b, e := testiLicenze.ReadFile(p); e == nil {
				m[strings.TrimPrefix(p, "internal/licenze/")] = string(b)
			}
		}
		return nil
	})
	licenze.Usa(m)
}

// menuMac: «Informazioni su Read This If You Can GUI» apre la finestra delle licenze dentro il programma.
// Su Windows e Linux non c'è menù: si apre col clic sul numero di versione.
func menuMac(app *App) *menu.Menu {
	if runtime.GOOS != "darwin" {
		return nil
	}
	m := menu.NewMenu()
	m.Append(menu.SubMenu("Read This If You Can GUI", menu.NewMenuFromItems(
		menu.Text(app.testoUI("Informazioni su Read This If You Can GUI e licenze…", "About Read This If You Can GUI and licenses…", "Acerca de Read This If You Can GUI y licencias…"), nil, func(_ *menu.CallbackData) {
			if app.ctx != nil {
				wr.EventsEmit(app.ctx, "apri-licenze")
			}
		}),
		menu.Separator(),
		menu.Text(app.testoUI("Nascondi Read This If You Can GUI", "Hide Read This If You Can GUI", "Ocultar Read This If You Can GUI"), keys.CmdOrCtrl("h"), func(_ *menu.CallbackData) { wr.Hide(app.ctx) }),
		menu.Separator(),
		menu.Text(app.testoUI("Esci da Read This If You Can GUI", "Quit Read This If You Can GUI", "Salir de Read This If You Can GUI"), keys.CmdOrCtrl("q"), func(_ *menu.CallbackData) { wr.Quit(app.ctx) }),
	)))
	m.Append(menu.EditMenu())
	return m
}

func main() {
	usaLicenzeIncorporate()
	app := NewApp()
	err := wails.Run(&options.App{
		Title:            "Read This If You Can GUI",
		Menu:             menuMac(app),
		Width:            1180,
		Height:           760,
		MinWidth:         860,
		MinHeight:        520,
		AssetServer:      &assetserver.Options{Assets: assets},
		BackgroundColour: &options.RGBA{R: 23, G: 25, B: 28, A: 255},
		OnStartup:        app.startup,
		DragAndDrop:      &options.DragAndDrop{EnableFileDrop: true, DisableWebViewDrop: true},
		Bind:             []interface{}{app},
		Mac: &mac.Options{
			TitleBar: mac.TitleBarHiddenInset(),
		},
	})
	if err != nil {
		log.Fatal(err)
	}
}
