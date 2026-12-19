// SPDX-License-Identifier: MIT

package main

import (
	"context"
	"image"
	"os"
	"strings"
	"testing"

	"readthisgui/internal/pdf"
)

func pagineProva() []paginaRis {
	return []paginaRis{
		{Righe: []pdf.RigaTesto{{Testo: "uno"}, {Testo: "due"}}},
		{Righe: []pdf.RigaTesto{{Testo: "tre"}}},
	}
}

func TestTestoAndataERitorno(t *testing.T) {
	pp := pagineProva()
	s := testoDaPagine(pp)
	if s != "=== Pagina 1 ===\nuno\ndue\n=== Pagina 2 ===\ntre\n" {
		t.Fatalf("testo: %q", s)
	}
	if err := applicaTesto(pp, "=== Pagina 1 ===\nUno\n=== Pagina 2 ===\nTre\nquattro\n"); err != nil {
		t.Fatal(err)
	}
	if pp[0].Righe[0].Testo != "Uno" || pp[0].Righe[1].Testo != "" || pp[1].Righe[0].Testo != "Tre quattro" {
		t.Fatalf("righe: %+v", pp)
	}
}

func TestSeparatoriToccati(t *testing.T) {
	if err := applicaTesto(pagineProva(), "uno\ndue\ntre\n"); err == nil {
		t.Fatal("senza separatori doveva rifiutare")
	}
	if err := applicaTesto(pagineProva(), "=== Pagina 1 ===\nuno\n"); err == nil {
		t.Fatal("con una pagina sola su due doveva rifiutare")
	}
}

func TestEsportoPaginaGirata(t *testing.T) {
	img := image.NewGray(image.Rect(0, 0, 40, 20))
	p := pdf.Pagina{Img: img, Uscita: &pdf.ImmagineUscita{W: 40, H: 20}, LargPt: 400, AltPt: 200}
	u := paginaPerEsporto(p, paginaRis{Rotazione: 90})
	if u.Img != p.Uscita || u.Giro != 90 || u.LargPt != 200 || u.AltPt != 400 || u.OcrW != 20 || u.OcrH != 40 {
		t.Fatalf("90°: %+v", u)
	}
	u = paginaPerEsporto(p, paginaRis{Rotazione: 180})
	if u.Giro != 180 || u.LargPt != 400 || u.OcrW != 40 {
		t.Fatalf("180°: %+v", u)
	}
	if u = paginaPerEsporto(pdf.Pagina{LargPt: 1, AltPt: 1}, paginaRis{}); u.Img != nil {
		t.Fatal("pagina senza immagine")
	}
}

func TestDestinazioni(t *testing.T) {
	if p, x, _ := destinazioni("a.pdf", "b", salvaTutti); p != "b.pdf" || x != "" {
		t.Fatal("un PDF si risalva solo come PDF")
	}
	if p, x, _ := destinazioni("a.png", "b", salvaTesto); p != "" || x != "b.txt" {
		t.Fatal("solo testo")
	}
	if p, x, _ := destinazioni("a.jpg", "b", salvaTutti); p != "b.pdf" || x != "b.txt" {
		t.Fatal("entrambi")
	}
	if _, _, err := destinazioni("a.jpg", "b", ""); err == nil {
		t.Fatal("scelta vuota accettata")
	}
}

// Due pagine nella stessa sessione del motore (--continuo); serve RTIYC_MOTORE (rtiyc-ocr compilato) e un modello.
func TestSessioneMotoreDuePagine(t *testing.T) {
	if mot := os.Getenv("RTIYC_MOTORE"); mot == "" {
		t.Skip("RTIYC_MOTORE non impostato")
	} else if _, err := os.Stat(mot); err != nil {
		t.Skip("motore non compilato")
	}
	if _, err := percorsoModello(); err != nil {
		t.Skip("modello assente")
	}
	// pagina con righe di «parole» nere
	g := image.NewGray(image.Rect(0, 0, 600, 200))
	for i := range g.Pix {
		g.Pix[i] = 240
	}
	for r := 0; r < 3; r++ {
		for x := 20; x < 560; x += 50 {
			for y := 30 + r*50; y < 50+r*50; y++ {
				for xx := x; xx < x+36; xx++ {
					g.Pix[y*g.Stride+xx] = 20
				}
			}
		}
	}
	s, err := avviaMotore(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	defer s.chiudi()
	for k := 0; k < 2; k++ {
		u, err := s.leggi(context.Background(), g)
		if err != nil {
			t.Fatalf("pagina %d: %v", k+1, err)
		}
		if u.Passo <= 0 || u.Modello == "" {
			t.Fatalf("pagina %d: passo %d, modello «%s» (serve un modello con la versione)", k+1, u.Passo, u.Modello)
		}
	}
}

// La barra in alto dice la versione del modello, non il passo; serve RTIYC_MOTORE e un modello con la versione.
func TestInfoModelloVersione(t *testing.T) {
	if os.Getenv("RTIYC_MOTORE") == "" {
		t.Skip("RTIYC_MOTORE non impostato")
	}
	if s := (&App{}).InfoModello(); !strings.HasPrefix(s, "modello rtiyc ") || strings.Contains(s, "passo") {
		t.Fatalf("barra del modello: «%s»", s)
	}
}
