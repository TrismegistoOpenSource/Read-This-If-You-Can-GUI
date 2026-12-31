// SPDX-License-Identifier: MIT
package main

import (
	wr "github.com/wailsapp/wails/v2/pkg/runtime"
	"runtime"
)

// ImpostaLingua sincronizza la lingua dei dialoghi nativi con l'interfaccia.
func (a *App) ImpostaLingua(lingua string) {
	if lingua != "en" && lingua != "es" {
		lingua = "it"
	}
	a.mu.Lock()
	a.lingua = lingua
	a.mu.Unlock()
	if runtime.GOOS == "darwin" && a.ctx != nil {
		wr.MenuSetApplicationMenu(a.ctx, menuMac(a))
		wr.MenuUpdateApplicationMenu(a.ctx)
	}
}

func (a *App) testoUI(it, en, es string) string {
	a.mu.Lock()
	lingua := a.lingua
	a.mu.Unlock()
	switch lingua {
	case "en":
		return en
	case "es":
		return es
	default:
		return it
	}
}
