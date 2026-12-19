// SPDX-License-Identifier: MIT

package pdf

import (
	"bytes"
	"compress/zlib"
	"errors"
	"io"
	"regexp"
	"strconv"
)

// Unione e rotazione di PDF, in Go puro (D-139): nessun programma da installare. Legge il file cercando gli oggetti uno dopo l'altro (non si fida
// della tabella degli indirizzi: così regge anche file con aggiornamenti incrementali), ricostruisce le pagine e scrive un PDF nuovo e pulito.
// Non legge i PDF cifrati e non conserva moduli, segnalibri e destinazioni con nome: le pagine, i loro contenuti, i font, le immagini e i link restano.
// La scrittura (unione e rotazione) sta in pdfunisci.go.

type (
	pdfNum  string // il numero come scritto nel file
	pdfName string // il nome, senza la barra, come scritto
	pdfStr  string // la stringa com'è, con le parentesi o i segni < >
	pdfRef  struct{ n, g int }
	pdfDict map[string]any
	pdfArr  []any
	pdfFlux struct {
		d   pdfDict
		raw []byte
	}
)

type pdfDoc struct {
	objs    map[int]any
	trailer pdfDict
}

var errPdfCifrato = errors.New("il PDF è protetto da password")

type pdfLettore struct {
	b []byte
	p int
}

func pdfSpazio(c byte) bool {
	return c == ' ' || c == '\t' || c == '\r' || c == '\n' || c == '\f' || c == 0
}
func pdfDelim(c byte) bool {
	switch c {
	case '(', ')', '<', '>', '[', ']', '{', '}', '/', '%':
		return true
	}
	return false
}

func (l *pdfLettore) salta() {
	for l.p < len(l.b) {
		c := l.b[l.p]
		if pdfSpazio(c) {
			l.p++
		} else if c == '%' {
			for l.p < len(l.b) && l.b[l.p] != '\n' && l.b[l.p] != '\r' {
				l.p++
			}
		} else {
			return
		}
	}
}

func (l *pdfLettore) parola() string {
	s := l.p
	for l.p < len(l.b) && !pdfSpazio(l.b[l.p]) && !pdfDelim(l.b[l.p]) {
		l.p++
	}
	return string(l.b[s:l.p])
}

func (l *pdfLettore) valore(prof int) (any, error) {
	if prof > 60 {
		return nil, errors.New("PDF troppo annidato")
	}
	l.salta()
	if l.p >= len(l.b) {
		return nil, errors.New("PDF troncato")
	}
	c := l.b[l.p]
	switch {
	case c == '<' && l.p+1 < len(l.b) && l.b[l.p+1] == '<':
		l.p += 2
		d := pdfDict{}
		for {
			l.salta()
			if l.p+1 < len(l.b) && l.b[l.p] == '>' && l.b[l.p+1] == '>' {
				l.p += 2
				return d, nil
			}
			if l.p >= len(l.b) || l.b[l.p] != '/' {
				return nil, errors.New("PDF rovinato (chiave)")
			}
			l.p++
			k := l.parola()
			v, err := l.valore(prof + 1)
			if err != nil {
				return nil, err
			}
			d[k] = v
		}
	case c == '[':
		l.p++
		a := pdfArr{}
		for {
			l.salta()
			if l.p < len(l.b) && l.b[l.p] == ']' {
				l.p++
				return a, nil
			}
			v, err := l.valore(prof + 1)
			if err != nil {
				return nil, err
			}
			a = append(a, v)
		}
	case c == '(':
		s, n := l.p, 0
		for l.p < len(l.b) {
			switch l.b[l.p] {
			case '\\':
				l.p++
			case '(':
				n++
			case ')':
				n--
			}
			l.p++
			if n == 0 {
				return pdfStr(l.b[s:l.p]), nil
			}
		}
		return nil, errors.New("PDF rovinato (stringa)")
	case c == '<':
		s := l.p
		for l.p < len(l.b) && l.b[l.p] != '>' {
			l.p++
		}
		l.p++
		return pdfStr(l.b[s:min(l.p, len(l.b))]), nil
	case c == '/':
		l.p++
		return pdfName(l.parola()), nil
	}
	t := l.parola()
	switch t {
	case "":
		l.p++
		return nil, errors.New("PDF rovinato (simbolo)")
	case "true":
		return true, nil
	case "false":
		return false, nil
	case "null":
		return nil, nil
	}
	if !(t[0] >= '0' && t[0] <= '9' || t[0] == '-' || t[0] == '+' || t[0] == '.') {
		return nil, errors.New("PDF rovinato (parola " + troncaRune(t, 12) + ")")
	}
	if n, err := strconv.Atoi(t); err == nil && n >= 0 { // forse «12 0 R»
		save := l.p
		l.salta()
		g := l.parola()
		if gn, err := strconv.Atoi(g); err == nil && gn >= 0 {
			l.salta()
			if l.p < len(l.b) && l.b[l.p] == 'R' && (l.p+1 >= len(l.b) || pdfSpazio(l.b[l.p+1]) || pdfDelim(l.b[l.p+1])) {
				l.p++
				return pdfRef{n, gn}, nil
			}
		}
		l.p = save
	}
	return pdfNum(t), nil
}

var rePdfOggetto = regexp.MustCompile(`(\d{1,10})\s+(\d{1,5})\s+obj\b|\btrailer\b`)

// leggiPDF: cerca gli oggetti in ordine di file (l'ultimo che ridefinisce un numero vince).
func leggiPDF(b []byte) (*pdfDoc, error) {
	if !bytes.Contains(b[:min(len(b), 1024)], []byte("%PDF-")) {
		return nil, errors.New("non è un PDF")
	}
	d := &pdfDoc{objs: map[int]any{}, trailer: pdfDict{}}
	var flussi []int
	pos := 0
	for pos < len(b) {
		m := rePdfOggetto.FindSubmatchIndex(b[pos:])
		if m == nil {
			break
		}
		l := &pdfLettore{b: b, p: pos + m[1]}
		if m[2] < 0 { // trailer
			if v, err := l.valore(0); err == nil {
				if t, ok := v.(pdfDict); ok {
					for k, x := range t {
						d.trailer[k] = x
					}
				}
			}
			pos = max(l.p, pos+m[1])
			continue
		}
		num, _ := strconv.Atoi(string(b[pos+m[2] : pos+m[3]]))
		v, err := l.valore(0)
		if err != nil {
			pos += m[1]
			continue
		}
		if dict, ok := v.(pdfDict); ok {
			save := l.p
			l.salta()
			if bytes.HasPrefix(b[l.p:], []byte("stream")) {
				l.p += 6
				if l.p < len(b) && b[l.p] == '\r' {
					l.p++
				}
				if l.p < len(b) && b[l.p] == '\n' {
					l.p++
				}
				ini, fine := l.p, -1
				if ln, ok := dict["Length"].(pdfNum); ok {
					if n, err := strconv.Atoi(string(ln)); err == nil && n >= 0 && ini+n <= len(b) {
						r := &pdfLettore{b: b, p: ini + n}
						r.salta()
						if bytes.HasPrefix(b[r.p:], []byte("endstream")) {
							fine = ini + n
							l.p = r.p + 9
						}
					}
				}
				if fine < 0 {
					i := bytes.Index(b[ini:], []byte("endstream"))
					if i < 0 {
						pos = ini
						continue
					}
					fine = ini + i
					l.p = fine + 9
					raw := b[ini:fine]
					if bytes.HasSuffix(raw, []byte("\r\n")) {
						fine -= 2
					} else if bytes.HasSuffix(raw, []byte("\n")) || bytes.HasSuffix(raw, []byte("\r")) {
						fine--
					}
				}
				v = &pdfFlux{d: dict, raw: b[ini:fine]}
				if t, _ := dict["Type"].(pdfName); t == "ObjStm" {
					flussi = append(flussi, num)
				} else if t == "XRef" {
					for _, k := range []string{"Root", "Encrypt", "ID"} {
						if x, ok := dict[k]; ok {
							d.trailer[k] = x
						}
					}
				}
			} else {
				l.p = save
			}
		}
		d.objs[num] = v
		pos = max(l.p, pos+m[1])
	}
	for _, n := range flussi { // gli oggetti dentro agli «object stream»
		if f, ok := d.objs[n].(*pdfFlux); ok {
			if err := d.apriFlusso(f); err != nil {
				return nil, err
			}
		}
	}
	if _, ok := d.trailer["Encrypt"]; ok {
		return nil, errPdfCifrato
	}
	if _, ok := d.trailer["Root"]; !ok {
		for n, v := range d.objs {
			if x, ok := v.(pdfDict); ok && x["Type"] == pdfName("Catalog") {
				d.trailer["Root"] = pdfRef{n, 0}
			}
		}
	}
	if _, ok := d.trailer["Root"]; !ok {
		return nil, errors.New("PDF rovinato (manca il catalogo)")
	}
	return d, nil
}

func (d *pdfDoc) apriFlusso(f *pdfFlux) error {
	dati, err := f.decodifica()
	if err != nil {
		return err
	}
	nn, _ := strconv.Atoi(string(num(f.d["N"])))
	first, _ := strconv.Atoi(string(num(f.d["First"])))
	if nn < 0 || nn > 200000 || first < 0 || first > len(dati) {
		return errors.New("PDF rovinato (flusso di oggetti)")
	}
	l := &pdfLettore{b: dati}
	type coppia struct{ n, off int }
	var cs []coppia
	for i := 0; i < nn; i++ {
		l.salta()
		a, b := l.parola(), ""
		l.salta()
		b = l.parola()
		x, e1 := strconv.Atoi(a)
		y, e2 := strconv.Atoi(b)
		if e1 != nil || e2 != nil {
			return errors.New("PDF rovinato (indice del flusso)")
		}
		cs = append(cs, coppia{x, y})
	}
	for _, c := range cs {
		if first+c.off >= len(dati) {
			continue
		}
		r := &pdfLettore{b: dati, p: first + c.off}
		if v, err := r.valore(0); err == nil {
			if _, esiste := d.objs[c.n]; !esiste { // un oggetto «normale» più recente non si sovrascrive
				d.objs[c.n] = v
			}
		}
	}
	return nil
}

func num(v any) pdfNum { n, _ := v.(pdfNum); return n }

// decodifica: solo un filtro Flate semplice (il solo che serve per gli object stream).
func (f *pdfFlux) decodifica() ([]byte, error) {
	filtro := f.d["Filter"]
	if a, ok := filtro.(pdfArr); ok && len(a) == 1 {
		filtro = a[0]
	}
	if filtro != pdfName("FlateDecode") {
		return nil, errors.New("PDF con un tipo di compressione non supportato")
	}
	if dp, ok := f.d["DecodeParms"].(pdfDict); ok {
		if p, ok := dp["Predictor"].(pdfNum); ok && p != "1" {
			return nil, errors.New("PDF con un tipo di compressione non supportato")
		}
	}
	z, err := zlib.NewReader(bytes.NewReader(f.raw))
	if err != nil {
		return nil, errors.New("PDF rovinato (compressione)")
	}
	defer z.Close()
	out, err := io.ReadAll(io.LimitReader(z, 256<<20))
	if err != nil && len(out) == 0 {
		return nil, errors.New("PDF rovinato (compressione)")
	}
	return out, nil
}

func (d *pdfDoc) risolvi(v any) any {
	for i := 0; i < 20; i++ {
		r, ok := v.(pdfRef)
		if !ok {
			return v
		}
		v = d.objs[r.n]
	}
	return nil
}

func (d *pdfDoc) dizionario(v any) pdfDict {
	switch x := d.risolvi(v).(type) {
	case pdfDict:
		return x
	case *pdfFlux:
		return x.d
	}
	return nil
}

type paginaPDF struct {
	num  int // il numero dell'oggetto originale (0 se sconosciuto)
	dict pdfDict
}

var attributiEreditati = []string{"Resources", "MediaBox", "CropBox", "Rotate"}

// pagine: le pagine nell'ordine del documento, con gli attributi ereditati scritti dentro.
func (d *pdfDoc) pagine() ([]paginaPDF, error) {
	root := d.dizionario(d.trailer["Root"])
	if root == nil {
		return nil, errors.New("PDF rovinato (catalogo)")
	}
	var out []paginaPDF
	visti := map[int]bool{}
	var cammina func(v any, ered pdfDict, prof int) error
	cammina = func(v any, ered pdfDict, prof int) error {
		if prof > 40 || len(out) > 5000 {
			return errors.New("PDF troppo grande o rovinato")
		}
		num := 0
		if r, ok := v.(pdfRef); ok {
			if visti[r.n] {
				return nil
			}
			visti[r.n] = true
			num = r.n
		}
		nodo := d.dizionario(v)
		if nodo == nil {
			return nil
		}
		if kids, ok := d.risolvi(nodo["Kids"]).(pdfArr); ok && nodo["Type"] != pdfName("Page") {
			e := pdfDict{}
			for k, x := range ered {
				e[k] = x
			}
			for _, k := range attributiEreditati {
				if x, ok := nodo[k]; ok {
					e[k] = x
				}
			}
			for _, k := range kids {
				if err := cammina(k, e, prof+1); err != nil {
					return err
				}
			}
			return nil
		}
		p := pdfDict{}
		for k, x := range nodo {
			p[k] = x
		}
		for _, k := range attributiEreditati {
			if _, ok := p[k]; !ok {
				if x, ok := ered[k]; ok {
					p[k] = x
				}
			}
		}
		delete(p, "Parent")
		out = append(out, paginaPDF{num: num, dict: p})
		return nil
	}
	if err := cammina(root["Pages"], pdfDict{}, 0); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, errors.New("il PDF non ha pagine")
	}
	return out, nil
}

// contaPaginePDF: quante pagine ha un PDF (0 se non si legge).
func contaPaginePDF(b []byte) int {
	d, err := leggiPDF(b)
	if err != nil {
		return 0
	}
	p, err := d.pagine()
	if err != nil {
		return 0
	}
	return len(p)
}
