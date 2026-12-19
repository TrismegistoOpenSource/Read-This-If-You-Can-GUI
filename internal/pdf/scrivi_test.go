// SPDX-License-Identifier: MIT

package pdf

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func scriviERileggi(t *testing.T, u *ImmagineUscita, w, h int) ([]byte, Pagina) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "prova-ocr.pdf")
	pag := []PaginaUscita{{Img: u, LargPt: float64(w), AltPt: float64(h), OcrW: w, OcrH: h, Righe: []RigaTesto{{X: 10, Y: 10, W: 200, H: 30, Testo: "Città (prova) €"}}}}
	if err := ScriviRicercabile(p, pag, false); err != nil {
		t.Fatal(err)
	}
	if err := ScriviRicercabile(p, pag, false); err == nil {
		t.Fatal("ha sovrascritto un file esistente")
	}
	b, _ := os.ReadFile(p)
	if n, err := NumeroPagine(b); err != nil || n != 1 {
		t.Fatalf("pagine %d, %v", n, err)
	}
	r, err := LeggiPagina(b, 0)
	if err != nil || r.Img == nil || r.Uscita == nil {
		t.Fatalf("rilettura: %v %s", err, r.Errore)
	}
	return b, r
}

func TestScriviERileggiGrigio(t *testing.T) {
	img := image.NewGray(image.Rect(0, 0, 400, 300))
	for i := range img.Pix {
		img.Pix[i] = byte(i % 251)
	}
	u, err := ImmagineSenzaPerdite(img)
	if err != nil || !strings.Contains(u.Diz, "/DeviceGray") {
		t.Fatalf("grigio: %v %q", err, u.Diz)
	}
	b, r := scriviERileggi(t, u, 400, 300)
	if !bytes.Equal(r.Img.Pix, img.Pix) {
		t.Fatal("immagine diversa dopo la rilettura")
	}
	d, _ := leggiPDF(b)
	pp, _ := d.pagine()
	c, _ := d.datiFlusso(d.risolvi(pp[0].dict["Contents"]).(*pdfFlux), 1<<20)
	if !bytes.Contains(c, []byte(`(Citt\340 \(prova\) \200) Tj`)) {
		t.Fatalf("testo nascosto mancante: %s", c)
	}
}

// Un'immagine a colori resta a colori, e rileggendo il PDF esportato si ricopia identica.
func TestColoriRestano(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 400, 300))
	for i := range img.Pix {
		img.Pix[i] = byte(i % 253)
		if i%4 == 3 {
			img.Pix[i] = 255
		}
	}
	u, err := ImmagineSenzaPerdite(img)
	if err != nil || !strings.Contains(u.Diz, "/DeviceRGB") {
		t.Fatalf("colori persi: %v %q", err, u.Diz)
	}
	_, r := scriviERileggi(t, u, 400, 300)
	if !bytes.Equal(r.Uscita.Dati, u.Dati) || !strings.Contains(r.Uscita.Diz, "/DeviceRGB") {
		t.Fatalf("il PDF riletto non ricopia l'immagine com'era: %q", r.Uscita.Diz)
	}
}

// Un JPEG a colori entra nel PDF byte per byte, senza ricompressione.
func TestJPEGCopiato(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 400, 300))
	for y := 0; y < 300; y++ {
		for x := 0; x < 400; x++ {
			img.Set(x, y, color.RGBA{uint8(x), uint8(y), 90, 255})
		}
	}
	var j bytes.Buffer
	if err := jpeg.Encode(&j, img, nil); err != nil {
		t.Fatal(err)
	}
	dec, _ := jpeg.Decode(bytes.NewReader(j.Bytes()))
	u, err := ImmagineDaFile(j.Bytes(), dec)
	if err != nil || !bytes.Equal(u.Dati, j.Bytes()) || !strings.Contains(u.Diz, "/DCTDecode") || !strings.Contains(u.Diz, "/DeviceRGB") {
		t.Fatalf("JPEG non copiato com'è: %v %q", err, u.Diz)
	}
	_, r := scriviERileggi(t, u, 400, 300)
	if !bytes.Equal(r.Uscita.Dati, j.Bytes()) {
		t.Fatal("il JPEG nel PDF è cambiato")
	}
}

// La matrice che gira l'immagine sulla pagina mette ogni punto dove lo mette ruotaImmagine (in senso orario).
func TestMatriceGiro(t *testing.T) {
	const w, h = 8, 5
	for _, gradi := range []int{0, 90, 180, 270} {
		for _, pt := range [][2]int{{0, 0}, {7, 0}, {2, 3}, {7, 4}} {
			g := image.NewGray(image.Rect(0, 0, w, h))
			g.Pix[pt[1]*w+pt[0]] = 255
			ruotata := ruotaImmagine(g, gradi).(*image.Gray)
			W, H := ruotata.Rect.Dx(), ruotata.Rect.Dy()
			var cx, cy int
			for i, v := range ruotata.Pix {
				if v == 255 {
					cx, cy = i%ruotata.Stride, i/ruotata.Stride
				}
			}
			m := matriceGiro(gradi, float64(W), float64(H))
			u, v := (float64(pt[0])+0.5)/w, 1-(float64(pt[1])+0.5)/h
			X, Y := m[0]*u+m[2]*v+m[4], m[1]*u+m[3]*v+m[5]
			if int(X) != cx || int(float64(H)-Y) != cy {
				t.Fatalf("%d°, punto %v: matrice (%.1f, %.1f), ruotaImmagine (%d, %d)", gradi, pt, X, float64(H)-Y, cx, cy)
			}
		}
	}
}
