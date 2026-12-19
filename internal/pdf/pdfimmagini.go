// SPDX-License-Identifier: MIT

package pdf

import (
	"bytes"
	"compress/zlib"
	"encoding/ascii85"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg" // le immagini DCTDecode dei PDF sono JPEG
	"io"
	"sort"
	"strconv"
)

// Le immagini di pagina dei PDF scansionati, in Go puro, per l'OCR incorporato (nessun pdftoppm).
//
// Cosa si legge: JPEG (DCTDecode), dati grezzi compressi con Flate (anche con predittori PNG e TIFF),
// ASCIIHex, ASCII85 e RunLength, in grigio, RGB, CMYK e a 1 bit. Cosa NO (la pagina resta «senza testo»):
// CCITT (fax), JBIG2, JPEG 2000, LZW e colori indicizzati. Le scansioni «compatte» di alcuni scanner
// usano JBIG2 o CCITT: sono il limite noto di questa versione (DA-FARE.md, sezione OCR).

const (
	minPixelImmaginePDF = 100_000 // sotto è un logo o una decorazione, non una pagina scansionata
	maxImmaginiPagina   = 2
	maxDecompressa      = 400 << 20
)

type immaginePagina struct {
	img    image.Image
	dpi    int             // 0 = sconosciuto
	uscita *ImmagineUscita // l'originale da copiare nel PDF esportato; nil = si scrive img
}

type immagineCandidata struct {
	nome string
	f    *pdfFlux
	w, h int
}

// immaginiPagina restituisce le immagini grandi della pagina (di solito una: la scansione), già
// raddrizzate secondo /Rotate, dalla più grande.
func (d *pdfDoc) immaginiPagina(p paginaPDF) []immaginePagina {
	var cand []immagineCandidata
	visti := map[*pdfFlux]bool{}
	var raccogli func(risorse any, prof int)
	raccogli = func(risorse any, prof int) {
		xo := d.dizionario(d.dizionario(risorse)["XObject"])
		for nome, v := range xo {
			f, ok := d.risolvi(v).(*pdfFlux)
			if !ok || visti[f] {
				continue
			}
			visti[f] = true
			switch d.risolvi(f.d["Subtype"]) {
			case pdfName("Image"):
				w, h := d.intero(f.d["Width"]), d.intero(f.d["Height"])
				if w <= 0 || h <= 0 || int64(w)*int64(h) < minPixelImmaginePDF || int64(w)*int64(h) > MaxPixel {
					continue
				}
				cand = append(cand, immagineCandidata{nome, f, w, h})
			case pdfName("Form"): // alcuni scanner mettono la scansione dentro un modulo
				if prof < 3 {
					raccogli(f.d["Resources"], prof+1)
				}
			}
		}
	}
	raccogli(p.dict["Resources"], 0)
	sort.Slice(cand, func(i, j int) bool {
		ai, aj := cand[i].w*cand[i].h, cand[j].w*cand[j].h
		if ai != aj {
			return ai > aj
		}
		return cand[i].nome < cand[j].nome
	})
	if len(cand) > maxImmaginiPagina {
		cand = cand[:maxImmaginiPagina]
	}
	larg, alt := d.dimensioniPagina(p)
	rot := ((d.intero(p.dict["Rotate"]) % 360) + 360) % 360
	var out []immaginePagina
	for _, c := range cand {
		img, err := d.immagineDaFlusso(c.f, c.w, c.h)
		if err != nil {
			continue
		}
		if rot != 0 {
			img = ruotaImmagine(img, rot)
		}
		dpi := 0
		if larg > 0 && alt > 0 {
			// il lato lungo dell'immagine sul lato lungo della pagina (la rotazione non conta)
			lungoImg, lungoPag := max(c.w, c.h), max(larg, alt)
			dpi = int(float64(lungoImg)/(lungoPag/72) + 0.5)
			if dpi < 70 || dpi > 1200 {
				dpi = 0
			}
		}
		out = append(out, immaginePagina{img: img, dpi: dpi, uscita: d.immagineUscitaDaFlusso(c.f, c.w, c.h, rot)})
	}
	return out
}

func (d *pdfDoc) intero(v any) int {
	n, err := strconv.ParseFloat(string(num(d.risolvi(v))), 64)
	if err != nil || n < -1e9 || n > 1e9 {
		return 0
	}
	return int(n)
}

// dimensioniPagina: larghezza e altezza in punti (1/72 di pollice) dal MediaBox; 0 se manca.
func (d *pdfDoc) dimensioniPagina(p paginaPDF) (float64, float64) {
	a, ok := d.risolvi(p.dict["MediaBox"]).(pdfArr)
	if !ok || len(a) != 4 {
		return 0, 0
	}
	var v [4]float64
	for i := range v {
		f, err := strconv.ParseFloat(string(num(d.risolvi(a[i]))), 64)
		if err != nil {
			return 0, 0
		}
		v[i] = f
	}
	w, h := v[2]-v[0], v[3]-v[1]
	if w < 0 {
		w = -w
	}
	if h < 0 {
		h = -h
	}
	return w, h
}

// errFiltroNonSupportato dice quale compressione non si sa leggere.
type errFiltroNonSupportato string

func (e errFiltroNonSupportato) Error() string {
	return "immagine PDF con compressione non supportata: " + string(e)
}

// immagineDaFlusso decodifica un'immagine PDF (XObject) in un'immagine Go.
func (d *pdfDoc) immagineDaFlusso(f *pdfFlux, w, h int) (image.Image, error) {
	filtri := d.nomiFiltri(f.d["Filter"])
	parm := d.parametriFiltri(f.d, len(filtri))
	dati := f.raw
	var err error
	// un'immagine non può contenere più dati di quelli che le sue misure dichiarano (8 byte per punto al massimo)
	limite := int64(maxDecompressa)
	if v := int64(w)*int64(h)*8 + int64(h) + 4096; v < limite {
		limite = v
	}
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
		case "DCTDecode", "DCT":
			if i != len(filtri)-1 {
				return nil, errFiltroNonSupportato("JPEG non in fondo alla catena")
			}
			img, _, err := image.Decode(bytes.NewReader(dati))
			return img, err
		default:
			return nil, errFiltroNonSupportato(nome)
		}
		if err != nil {
			return nil, err
		}
	}
	return d.campioniInImmagine(f.d, dati, w, h)
}

// nomiFiltri: un nome o una lista di nomi → lista di stringhe.
func (d *pdfDoc) nomiFiltri(v any) []string {
	switch x := d.risolvi(v).(type) {
	case pdfName:
		return []string{string(x)}
	case pdfArr:
		var r []string
		for _, e := range x {
			if n, ok := d.risolvi(e).(pdfName); ok {
				r = append(r, string(n))
			}
		}
		return r
	}
	return nil
}

// parametriFiltri: i DecodeParms, uno per filtro (dizionari vuoti dove non ci sono).
func (d *pdfDoc) parametriFiltri(dict pdfDict, n int) []pdfDict {
	r := make([]pdfDict, n)
	for i := range r {
		r[i] = pdfDict{}
	}
	v := d.risolvi(dict["DecodeParms"])
	if v == nil {
		v = d.risolvi(dict["DP"])
	}
	switch x := v.(type) {
	case pdfDict:
		if n >= 1 {
			r[n-1] = x // un solo dizionario: vale per l'unico filtro (o per l'ultimo)
			if n == 1 {
				r[0] = x
			}
		}
	case pdfArr:
		for i := 0; i < n && i < len(x); i++ {
			if m := d.dizionario(x[i]); m != nil {
				r[i] = m
			}
		}
	}
	return r
}

func (d *pdfDoc) flate(raw []byte, parm pdfDict, limite int64) ([]byte, error) {
	z, err := zlib.NewReader(bytes.NewReader(raw))
	if err != nil {
		return nil, errors.New("PDF rovinato (compressione dell'immagine)")
	}
	defer z.Close()
	out, err := io.ReadAll(io.LimitReader(z, limite))
	if err != nil && len(out) == 0 {
		return nil, errors.New("PDF rovinato (compressione dell'immagine)")
	}
	pred := d.intero(parm["Predictor"])
	if pred <= 1 {
		return out, nil
	}
	colori, bpc, colonne := d.intero(parm["Colors"]), d.intero(parm["BitsPerComponent"]), d.intero(parm["Columns"])
	if colori == 0 {
		colori = 1
	}
	if bpc == 0 {
		bpc = 8
	}
	if colonne == 0 {
		colonne = 1
	}
	if colori < 1 || colori > 8 || colonne < 1 || colonne > 1<<20 || (bpc != 1 && bpc != 2 && bpc != 4 && bpc != 8 && bpc != 16) {
		return nil, errors.New("PDF con predittore non valido")
	}
	if pred == 2 {
		return predittoreTIFF(out, colori, bpc, colonne)
	}
	return predittorePNG(out, colori, bpc, colonne)
}

// predittorePNG toglie i filtri di riga di tipo PNG (None, Sub, Up, Average, Paeth).
func predittorePNG(in []byte, colori, bpc, colonne int) ([]byte, error) {
	riga := (colori*bpc*colonne + 7) / 8
	bpp := max(1, (colori*bpc+7)/8)
	n := len(in) / (riga + 1)
	if n == 0 {
		return nil, errors.New("PDF rovinato (predittore)")
	}
	out := make([]byte, n*riga)
	for y := 0; y < n; y++ {
		tipo := in[y*(riga+1)]
		src := in[y*(riga+1)+1 : (y+1)*(riga+1)]
		cur := out[y*riga : (y+1)*riga]
		var su []byte
		if y > 0 {
			su = out[(y-1)*riga : y*riga]
		}
		for x := 0; x < riga; x++ {
			var a, b, c byte
			if x >= bpp {
				a = cur[x-bpp]
			}
			if su != nil {
				b = su[x]
				if x >= bpp {
					c = su[x-bpp]
				}
			}
			switch tipo {
			case 0:
				cur[x] = src[x]
			case 1:
				cur[x] = src[x] + a
			case 2:
				cur[x] = src[x] + b
			case 3:
				cur[x] = src[x] + byte((int(a)+int(b))/2)
			case 4:
				cur[x] = src[x] + paeth(a, b, c)
			default:
				return nil, errors.New("PDF rovinato (filtro di riga)")
			}
		}
	}
	return out, nil
}

func paeth(a, b, c byte) byte {
	p := int(a) + int(b) - int(c)
	pa, pb, pc := abs(p-int(a)), abs(p-int(b)), abs(p-int(c))
	switch {
	case pa <= pb && pa <= pc:
		return a
	case pb <= pc:
		return b
	}
	return c
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// predittoreTIFF (Predictor 2): solo a 8 bit per componente, il caso comune.
func predittoreTIFF(in []byte, colori, bpc, colonne int) ([]byte, error) {
	if bpc != 8 {
		return nil, errFiltroNonSupportato("predittore TIFF non a 8 bit")
	}
	riga := colori * colonne
	for y := 0; (y+1)*riga <= len(in); y++ {
		r := in[y*riga : (y+1)*riga]
		for x := colori; x < riga; x++ {
			r[x] += r[x-colori]
		}
	}
	return in, nil
}

func asciiHex(in []byte) ([]byte, error) {
	var pulito []byte
	for _, c := range in {
		if c == '>' {
			break
		}
		if c > ' ' {
			pulito = append(pulito, c)
		}
	}
	if len(pulito)%2 == 1 {
		pulito = append(pulito, '0')
	}
	out := make([]byte, len(pulito)/2)
	if _, err := hex.Decode(out, pulito); err != nil {
		return nil, errors.New("PDF rovinato (ASCIIHex)")
	}
	return out, nil
}

func ascii85Decodifica(in []byte) ([]byte, error) {
	in = bytes.TrimSpace(in)
	in = bytes.TrimPrefix(in, []byte("<~"))
	if i := bytes.Index(in, []byte("~>")); i >= 0 {
		in = in[:i]
	}
	out, err := io.ReadAll(io.LimitReader(ascii85.NewDecoder(bytes.NewReader(in)), maxDecompressa))
	if err != nil {
		return nil, errors.New("PDF rovinato (ASCII85)")
	}
	return out, nil
}

func runLength(in []byte, limite int) ([]byte, error) {
	var out []byte
	for i := 0; i < len(in); {
		l := int(in[i])
		i++
		switch {
		case l == 128:
			return out, nil
		case l < 128:
			if i+l+1 > len(in) {
				return nil, errors.New("PDF rovinato (RunLength)")
			}
			out = append(out, in[i:i+l+1]...)
			i += l + 1
		default:
			if i >= len(in) {
				return nil, errors.New("PDF rovinato (RunLength)")
			}
			out = append(out, bytes.Repeat(in[i:i+1], 257-l)...)
			i++
		}
		if len(out) > limite {
			return nil, errors.New("PDF troppo grande")
		}
	}
	return out, nil
}

// componentiColore: quante componenti ha lo spazio colore; errore se non è tra quelli noti.
func (d *pdfDoc) componentiColore(cs any) (int, error) {
	switch x := d.risolvi(cs).(type) {
	case pdfName:
		switch string(x) {
		case "DeviceGray", "G", "CalGray":
			return 1, nil
		case "DeviceRGB", "RGB", "CalRGB":
			return 3, nil
		case "DeviceCMYK", "CMYK":
			return 4, nil
		}
		return 0, errFiltroNonSupportato("colore " + string(x))
	case pdfArr:
		if len(x) == 0 {
			break
		}
		nome, _ := d.risolvi(x[0]).(pdfName)
		switch string(nome) {
		case "ICCBased":
			if len(x) > 1 {
				if f, ok := d.risolvi(x[1]).(*pdfFlux); ok {
					if n := d.intero(f.d["N"]); n == 1 || n == 3 || n == 4 {
						return n, nil
					}
				}
			}
		case "CalGray":
			return 1, nil
		case "CalRGB":
			return 3, nil
		}
		return 0, errFiltroNonSupportato("colore " + string(nome))
	}
	return 0, errors.New("immagine PDF senza spazio colore")
}

// campioniInImmagine trasforma i campioni grezzi in un'immagine in grigio (l'OCR lavora in grigio).
func (d *pdfDoc) campioniInImmagine(dict pdfDict, dati []byte, w, h int) (image.Image, error) {
	bpc := d.intero(dict["BitsPerComponent"])
	comp := 1
	if m, _ := d.risolvi(dict["ImageMask"]).(bool); m {
		bpc, comp = 1, 1
	} else {
		var err error
		comp, err = d.componentiColore(dict["ColorSpace"])
		if err != nil {
			return nil, err
		}
	}
	if bpc != 1 && bpc != 2 && bpc != 4 && bpc != 8 && bpc != 16 {
		return nil, fmt.Errorf("immagine PDF con %d bit per componente non supportata", bpc)
	}
	riga := (w*comp*bpc + 7) / 8
	if riga == 0 || len(dati) < riga {
		return nil, errors.New("PDF rovinato (immagine vuota)")
	}
	righe := min(h, len(dati)/riga) // un'immagine troncata si legge fino a dove arriva
	invertiGrigio := false
	if dec, ok := d.risolvi(dict["Decode"]).(pdfArr); ok && len(dec) >= 2 && comp == 1 {
		if a, b := d.intero(dec[0]), d.intero(dec[1]); a == 1 && b == 0 {
			invertiGrigio = true
		}
	}
	g := image.NewGray(image.Rect(0, 0, w, righe))
	massimo := (1 << bpc) - 1
	campione := func(r []byte, i int) int { // i-esimo campione della riga, scalato 0..255
		switch bpc {
		case 8:
			return int(r[i])
		case 16:
			return int(r[2*i])
		}
		bit := i * bpc
		v := int(r[bit/8]>>(8-bpc-(bit%8))) & massimo
		return v * 255 / massimo
	}
	for y := 0; y < righe; y++ {
		r := dati[y*riga : (y+1)*riga]
		out := g.Pix[y*g.Stride : y*g.Stride+w]
		for x := 0; x < w; x++ {
			var v int
			switch comp {
			case 1:
				v = campione(r, x)
				if invertiGrigio {
					v = 255 - v
				}
			case 3:
				rr, gg, bb := campione(r, 3*x), campione(r, 3*x+1), campione(r, 3*x+2)
				v = (299*rr + 587*gg + 114*bb) / 1000
			case 4:
				c, m, ye, k := campione(r, 4*x), campione(r, 4*x+1), campione(r, 4*x+2), campione(r, 4*x+3)
				rr, gg, bb := (255-c)*(255-k)/255, (255-m)*(255-k)/255, (255-ye)*(255-k)/255
				v = (299*rr + 587*gg + 114*bb) / 1000
			}
			out[x] = byte(v)
		}
	}
	return g, nil
}

// ruotaImmagine ruota in senso orario di 90, 180 o 270 gradi (come /Rotate di una pagina PDF).
func ruotaImmagine(img image.Image, gradi int) image.Image {
	g, ok := img.(*image.Gray)
	if !ok {
		var err error
		if g, err = InGrigio(img); err != nil {
			return img
		}
	}
	w, h := g.Rect.Dx(), g.Rect.Dy()
	switch gradi {
	case 90:
		r := image.NewGray(image.Rect(0, 0, h, w))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				r.Pix[x*r.Stride+(h-1-y)] = g.Pix[y*g.Stride+x]
			}
		}
		return r
	case 180:
		r := image.NewGray(image.Rect(0, 0, w, h))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				r.Pix[(h-1-y)*r.Stride+(w-1-x)] = g.Pix[y*g.Stride+x]
			}
		}
		return r
	case 270:
		r := image.NewGray(image.Rect(0, 0, h, w))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				r.Pix[(w-1-x)*r.Stride+y] = g.Pix[y*g.Stride+x]
			}
		}
		return r
	}
	return img
}
