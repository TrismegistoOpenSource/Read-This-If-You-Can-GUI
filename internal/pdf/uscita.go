// SPDX-License-Identifier: MIT

package pdf

// L'immagine che va nel PDF esportato è quella dell'originale, non quella in grigio che legge il motore:
// un JPEG o un'immagine di un PDF si copiano byte per byte (stessi colori, nessuna ricompressione),
// le altre immagini si scrivono senza perdite, in grigio solo se l'originale era già grigio.

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"sort"
	"strings"
)

// ImmagineUscita: l'immagine di una pagina com'è nell'originale, pronta per un PDF.
type ImmagineUscita struct {
	W, H   int    // punti dell'immagine, prima di girarla
	Diz    string // voci del dizionario PDF (Width, Height, ColorSpace, Filter…), senza /Length; %ICC% = profilo colore
	Dati   []byte // il flusso com'è, già compresso
	ICC    []byte // profilo colore ICC (flusso com'è), se ColorSpace lo usa
	ICCDiz string
	Giro   int // gradi in senso orario di cui l'originale è girato sulla pagina (/Rotate del PDF)
}

// ImmagineDaFile prepara l'immagine di un file immagine: il JPEG in grigio o a colori si copia com'è,
// il resto si scrive senza perdite (la trasparenza diventa bianco).
func ImmagineDaFile(originale []byte, img image.Image) (*ImmagineUscita, error) {
	b := img.Bounds()
	if bytes.HasPrefix(originale, []byte{0xFF, 0xD8}) {
		if cfg, err := jpegConfig(originale); err == nil && cfg.Width == b.Dx() && cfg.Height == b.Dy() {
			cs := ""
			switch cfg.ColorModel {
			case color.GrayModel:
				cs = "/DeviceGray"
			case color.YCbCrModel:
				cs = "/DeviceRGB"
			}
			if cs != "" {
				return &ImmagineUscita{W: b.Dx(), H: b.Dy(), Dati: originale,
					Diz: fmt.Sprintf("/Width %d /Height %d /ColorSpace %s /BitsPerComponent 8 /Filter /DCTDecode", b.Dx(), b.Dy(), cs)}, nil
			}
		}
	}
	return ImmagineSenzaPerdite(img)
}

// ImmagineSenzaPerdite scrive l'immagine con Flate: in grigio se tutti i punti sono grigi, sennò RGB.
func ImmagineSenzaPerdite(img image.Image) (*ImmagineUscita, error) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return nil, fmt.Errorf("immagine vuota")
	}
	if int64(w)*int64(h) > MaxPixel {
		return nil, fmt.Errorf("immagine troppo grande")
	}
	if eGrigia(img) {
		g, err := InGrigio(img)
		if err != nil {
			return nil, err
		}
		return &ImmagineUscita{W: w, H: h, Dati: comprimi(g.Pix),
			Diz: fmt.Sprintf("/Width %d /Height %d /ColorSpace /DeviceGray /BitsPerComponent 8 /Filter /FlateDecode", w, h)}, nil
	}
	c := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(c, c.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(c, c.Bounds(), img, b.Min, draw.Over)
	pix := make([]byte, 0, w*h*3)
	for i := 0; i < len(c.Pix); i += 4 {
		pix = append(pix, c.Pix[i], c.Pix[i+1], c.Pix[i+2])
	}
	return &ImmagineUscita{W: w, H: h, Dati: comprimi(pix),
		Diz: fmt.Sprintf("/Width %d /Height %d /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /FlateDecode", w, h)}, nil
}

func jpegConfig(b []byte) (image.Config, error) { return jpeg.DecodeConfig(bytes.NewReader(b)) }

// eGrigia: vero se ogni punto ha rosso, verde e blu uguali (l'originale non perde niente in grigio).
func eGrigia(img image.Image) bool {
	switch m := img.(type) {
	case *image.Gray, *image.Gray16:
		return true
	case *image.YCbCr:
		for _, v := range m.Cb {
			if v != 128 {
				return false
			}
		}
		for _, v := range m.Cr {
			if v != 128 {
				return false
			}
		}
		return true
	case *image.RGBA:
		return pixGrigi(m.Pix)
	case *image.NRGBA:
		return pixGrigi(m.Pix)
	}
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bb, _ := img.At(x, y).RGBA()
			if r != g || g != bb {
				return false
			}
		}
	}
	return true
}

func pixGrigi(p []byte) bool {
	for i := 0; i+2 < len(p); i += 4 {
		if p[i] != p[i+1] || p[i+1] != p[i+2] {
			return false
		}
	}
	return true
}

// immagineUscitaDaFlusso copia l'immagine di un PDF com'è (flusso e dizionario); nil se il dizionario
// usa qualcosa che non si sa copiare da solo (allora si scrive l'immagine decodificata).
func (d *pdfDoc) immagineUscitaDaFlusso(f *pdfFlux, w, h, giro int) *ImmagineUscita {
	u := &ImmagineUscita{W: w, H: h, Dati: f.raw, Giro: giro}
	var voci []string
	for _, k := range []string{"Width", "Height", "BitsPerComponent", "Filter", "DecodeParms", "Decode", "ImageMask"} {
		v, c := f.d[k]
		if !c {
			continue
		}
		s, ok := d.semplice(v)
		if !ok {
			return nil
		}
		voci = append(voci, "/"+k+" "+s)
	}
	if v, c := f.d["ColorSpace"]; c {
		cs := d.risolvi(v)
		if a, ok := cs.(pdfArr); ok && len(a) == 2 && d.risolvi(a[0]) == pdfName("ICCBased") {
			p, ok := d.risolvi(a[1]).(*pdfFlux)
			if !ok {
				return nil
			}
			var pv []string
			for _, k := range []string{"N", "Filter", "DecodeParms"} {
				if x, c := p.d[k]; c {
					s, ok := d.semplice(x)
					if !ok {
						return nil
					}
					pv = append(pv, "/"+k+" "+s)
				}
			}
			u.ICC, u.ICCDiz = p.raw, strings.Join(pv, " ")
			voci = append(voci, "/ColorSpace %ICC%")
		} else {
			s, ok := d.semplice(cs)
			if !ok {
				return nil
			}
			voci = append(voci, "/ColorSpace "+s)
		}
	}
	u.Diz = strings.Join(voci, " ")
	return u
}

// semplice scrive un oggetto PDF fatto solo di nomi, numeri, stringhe, valori veri/falsi, liste e dizionari.
func (d *pdfDoc) semplice(v any) (string, bool) {
	switch x := d.risolvi(v).(type) {
	case pdfName:
		return "/" + string(x), true
	case pdfNum:
		return string(x), true
	case pdfStr:
		return string(x), true
	case bool:
		if x {
			return "true", true
		}
		return "false", true
	case nil:
		return "null", true
	case pdfArr:
		var p []string
		for _, e := range x {
			s, ok := d.semplice(e)
			if !ok {
				return "", false
			}
			p = append(p, s)
		}
		return "[" + strings.Join(p, " ") + "]", true
	case pdfDict:
		chiavi := make([]string, 0, len(x))
		for k := range x {
			chiavi = append(chiavi, k)
		}
		sort.Strings(chiavi)
		var p []string
		for _, k := range chiavi {
			s, ok := d.semplice(x[k])
			if !ok {
				return "", false
			}
			p = append(p, "/"+k+" "+s)
		}
		return "<< " + strings.Join(p, " ") + " >>", true
	}
	return "", false
}

// matriceGiro: la matrice «cm» che mette l'immagine sulla pagina larga W e alta H (già girata) dopo averla
// girata in senso orario di gradi (0, 90, 180, 270).
func matriceGiro(gradi int, W, H float64) [6]float64 {
	switch ((gradi % 360) + 360) % 360 {
	case 90:
		return [6]float64{0, -H, W, 0, 0, H}
	case 180:
		return [6]float64{-W, 0, 0, -H, W, H}
	case 270:
		return [6]float64{0, H, -W, 0, W, 0}
	}
	return [6]float64{W, 0, 0, H, 0, 0}
}
