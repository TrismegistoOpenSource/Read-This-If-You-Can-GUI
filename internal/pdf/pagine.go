// SPDX-License-Identifier: MIT

package pdf

// Parte pubblica del pacchetto: pdfunione.go e pdfimmagini.go vengono da Neuron 0.1.56
// (internal/nucleo), copiati senza cambiare la logica; qui ci sono solo i pezzi che in Neuron
// stavano altrove (datiFlusso, InGrigio, MaxPixel) e le funzioni usate dalla GUI.

import (
	"errors"
	"fmt"
	"image"
	"image/draw"
	"unicode/utf8"
)

func troncaRune(s string, max int) string {
	if len(s) <= max {
		return s
	}
	s = s[:max]
	for !utf8.ValidString(s) && len(s) > 0 {
		s = s[:len(s)-1]
	}
	return s
}

// MaxPixel: sopra questa area un'immagine si rifiuta (un A4 a 600 DPI sono circa 35 milioni).
const MaxPixel = 80_000_000

// InGrigio porta qualunque immagine a 8 bit di grigio su fondo bianco (la trasparenza diventa bianco).
func InGrigio(img image.Image) (*image.Gray, error) {
	b := img.Bounds()
	if b.Dx() <= 0 || b.Dy() <= 0 {
		return nil, errors.New("immagine vuota")
	}
	if int64(b.Dx())*int64(b.Dy()) > MaxPixel {
		return nil, fmt.Errorf("immagine troppo grande (%d×%d punti): il limite è %d milioni di punti", b.Dx(), b.Dy(), MaxPixel/1_000_000)
	}
	if g, ok := img.(*image.Gray); ok && g.Rect.Min == (image.Point{}) && g.Stride == g.Rect.Dx() {
		return g, nil
	}
	g := image.NewGray(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(g, g.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(g, g.Bounds(), img, b.Min, draw.Over)
	return g, nil
}

// datiFlusso decomprime un flusso (Flate, ASCIIHex, ASCII85, RunLength).
func (d *pdfDoc) datiFlusso(f *pdfFlux, limite int64) ([]byte, error) {
	filtri := d.nomiFiltri(f.d["Filter"])
	parm := d.parametriFiltri(f.d, len(filtri))
	dati := f.raw
	var err error
	for i, nome := range filtri {
		switch nome {
		case "FlateDecode", "Fl":
			dati, err = d.flate(dati, parm[i], limite)
		case "ASCIIHexDecode", "AHx":
			dati, err = asciiHex(dati)
		case "ASCII85Decode", "A85":
			dati, err = ascii85Decodifica(dati)
		case "RunLengthDecode", "RL":
			dati, err = runLength(dati, int(limite))
		default:
			return nil, errFiltroNonSupportato(nome)
		}
		if err != nil {
			return nil, err
		}
	}
	return dati, nil
}

// Pagina: l'immagine scansionata di una pagina e la sua misura in punti PDF.
type Pagina struct {
	Img    *image.Gray     // per il motore; nil se la pagina non ha un'immagine leggibile
	Uscita *ImmagineUscita // l'immagine originale, per l'esporto (nil se Img è nil)
	LargPt float64         // misura della pagina com'è mostrata (dopo /Rotate)
	AltPt  float64
	Errore string // perché Img è nil
}

// NumeroPagine conta le pagine senza decodificare le immagini.
func NumeroPagine(b []byte) (int, error) {
	d, err := leggiPDF(b)
	if err != nil {
		return 0, err
	}
	p, err := d.pagine()
	if err != nil {
		return 0, err
	}
	return len(p), nil
}

// LeggiPagina restituisce la pagina i (da 0): l'immagine più grande, già raddrizzata, in grigio.
func LeggiPagina(b []byte, i int) (Pagina, error) {
	d, err := leggiPDF(b)
	if err != nil {
		return Pagina{}, err
	}
	pp, err := d.pagine()
	if err != nil {
		return Pagina{}, err
	}
	if i < 0 || i >= len(pp) {
		return Pagina{}, fmt.Errorf("pagina %d inesistente", i+1)
	}
	w, h := d.dimensioniPagina(pp[i])
	if rot := ((d.intero(pp[i].dict["Rotate"]) % 360) + 360) % 360; rot%180 != 0 {
		w, h = h, w
	}
	out := Pagina{LargPt: w, AltPt: h}
	imm := d.immaginiPagina(pp[i])
	if len(imm) == 0 {
		out.Errore = "nessuna immagine leggibile (pagina di solo testo, oppure JBIG2, CCITT o JPEG 2000: non ancora letti)"
		return out, nil
	}
	g, err := InGrigio(imm[0].img)
	if err != nil {
		out.Errore = err.Error()
		return out, nil
	}
	out.Img = g
	out.Uscita = imm[0].uscita
	if out.Uscita == nil {
		if out.Uscita, err = ImmagineSenzaPerdite(imm[0].img); err != nil {
			out.Img, out.Errore = nil, err.Error()
		}
	}
	return out, nil
}
