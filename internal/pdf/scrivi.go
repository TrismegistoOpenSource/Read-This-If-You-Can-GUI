// SPDX-License-Identifier: MIT

package pdf

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"
)

// RigaTesto: una riga letta, in punti dell'immagine (origine in alto a sinistra).
type RigaTesto struct {
	X, Y, W, H int
	Testo      string
}

// PaginaUscita: immagine originale della pagina, misura in punti PDF, righe da mettere sotto (invisibili).
type PaginaUscita struct {
	Img        *ImmagineUscita // nil = pagina senza immagine
	Giro       int             // gradi in senso orario di cui il motore ha girato la pagina (si aggiungono a Img.Giro)
	LargPt     float64         // misura della pagina esportata (già girata)
	AltPt      float64
	OcrW, OcrH int // misura in punti dell'immagine letta dal motore, a cui si riferiscono le righe
	Righe      []RigaTesto
}

// winAnsi: il testo nascosto usa Courier (tutti i caratteri larghi 600/1000) in WinAnsiEncoding.
func winAnsi(s string) []byte {
	var b []byte
	for _, r := range s {
		switch {
		case r >= 0x20 && r < 0x7f, r >= 0xa0 && r <= 0xff:
			b = append(b, byte(r))
		default:
			m := map[rune]byte{'€': 0x80, '‚': 0x82, '„': 0x84, '…': 0x85, '‘': 0x91, '’': 0x92, '“': 0x93, '”': 0x94, '•': 0x95, '–': 0x96, '—': 0x97}
			if c, ok := m[r]; ok {
				b = append(b, c)
			} else {
				b = append(b, '?')
			}
		}
	}
	return b
}

func stringaPDF(b []byte) string {
	var o bytes.Buffer
	o.WriteByte('(')
	for _, c := range b {
		switch {
		case c == '(' || c == ')' || c == '\\':
			o.WriteByte('\\')
			o.WriteByte(c)
		case c < 0x20 || c >= 0x7f:
			fmt.Fprintf(&o, "\\%03o", c)
		default:
			o.WriteByte(c)
		}
	}
	o.WriteByte(')')
	return o.String()
}

func comprimi(b []byte) []byte {
	var o bytes.Buffer
	w, _ := zlib.NewWriterLevel(&o, zlib.BestSpeed)
	w.Write(b)
	w.Close()
	return o.Bytes()
}

func nf(f float64) string { return strconv.FormatFloat(f, 'f', 2, 64) }

// ScriviRicercabile scrive un PDF con l'immagine di ogni pagina e il testo letto, invisibile,
// sopra le righe: si può cercare e copiare. Non sovrascrive mai un file che c'è già.
// sovrascrivi: solo per rifare un file che questo programma ha già scritto.
func ScriviRicercabile(percorso string, pagine []PaginaUscita, sovrascrivi bool) error {
	type oggetto struct {
		corpo  string
		flusso []byte
	}
	var objs []oggetto
	nuovo := func() int { objs = append(objs, oggetto{}); return len(objs) }
	metti := func(n int, corpo string, flusso []byte) { objs[n-1] = oggetto{corpo, flusso} }
	catalogo, radice, font := nuovo(), nuovo(), nuovo()
	metti(catalogo, fmt.Sprintf("<< /Type /Catalog /Pages %d 0 R >>", radice), nil)
	metti(font, "<< /Type /Font /Subtype /Type1 /BaseFont /Courier /Encoding /WinAnsiEncoding >>", nil)
	var kids []string
	for _, p := range pagine {
		pag, cont := nuovo(), nuovo()
		kids = append(kids, fmt.Sprintf("%d 0 R", pag))
		W, H := p.LargPt, p.AltPt
		var c bytes.Buffer
		risorse := fmt.Sprintf("/Font << /F1 %d 0 R >>", font)
		if p.Img != nil {
			im := nuovo()
			diz := p.Img.Diz
			if p.Img.ICC != nil {
				icc := nuovo()
				metti(icc, fmt.Sprintf("<< %s /Length %d >>", p.Img.ICCDiz, len(p.Img.ICC)), p.Img.ICC)
				diz = strings.ReplaceAll(diz, "%ICC%", fmt.Sprintf("[/ICCBased %d 0 R]", icc))
			}
			metti(im, fmt.Sprintf("<< /Type /XObject /Subtype /Image %s /Length %d >>", diz, len(p.Img.Dati)), p.Img.Dati)
			m := matriceGiro(p.Img.Giro+p.Giro, W, H)
			fmt.Fprintf(&c, "q %s %s %s %s %s %s cm /Im0 Do Q\n", nf(m[0]), nf(m[1]), nf(m[2]), nf(m[3]), nf(m[4]), nf(m[5]))
			risorse += fmt.Sprintf(" /XObject << /Im0 %d 0 R >>", im)
		}
		iw, ih := max(p.OcrW, 1), max(p.OcrH, 1)
		sx, sy := W/float64(iw), H/float64(ih)
		c.WriteString("BT 3 Tr\n")
		for _, r := range p.Righe {
			n := utf8.RuneCountInString(r.Testo)
			if n == 0 || r.H <= 0 {
				continue
			}
			fs := float64(r.H) * sy
			tz := 100 * float64(r.W) * sx / (float64(n) * 0.6 * fs)
			x := float64(r.X) * sx
			y := H - float64(r.Y+r.H)*sy + 0.2*fs
			fmt.Fprintf(&c, "/F1 %s Tf %s Tz 1 0 0 1 %s %s Tm %s Tj\n", nf(fs), nf(tz), nf(x), nf(y), stringaPDF(winAnsi(r.Testo)))
		}
		c.WriteString("ET\n")
		metti(pag, fmt.Sprintf("<< /Type /Page /Parent %d 0 R /MediaBox [0 0 %s %s] /Resources << %s >> /Contents %d 0 R >>", radice, nf(W), nf(H), risorse, cont), nil)
		cc := comprimi(c.Bytes())
		metti(cont, fmt.Sprintf("<< /Length %d /Filter /FlateDecode >>", len(cc)), cc)
	}
	metti(radice, fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), len(pagine)), nil)

	var out bytes.Buffer
	out.WriteString("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")
	offset := make([]int, len(objs))
	for i, o := range objs {
		offset[i] = out.Len()
		fmt.Fprintf(&out, "%d 0 obj\n%s", i+1, o.corpo)
		if o.flusso != nil {
			out.WriteString("\nstream\n")
			out.Write(o.flusso)
			out.WriteString("\nendstream")
		}
		out.WriteString("\nendobj\n")
	}
	xref := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(objs)+1)
	for _, o := range offset {
		fmt.Fprintf(&out, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root %d 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objs)+1, catalogo, xref)
	return scriviNuovo(percorso, out.Bytes(), sovrascrivi)
}

// scriviNuovo scrive in un file temporaneo accanto e poi lo rinomina; si ferma se la destinazione c'è già.
func scriviNuovo(percorso string, dati []byte, sovrascrivi bool) error {
	if _, err := os.Lstat(percorso); err == nil && !sovrascrivi {
		return fmt.Errorf("%s esiste già", filepath.Base(percorso))
	}
	tmp, err := os.CreateTemp(filepath.Dir(percorso), ".rtiyc-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(dati); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), percorso)
}

// ScriviTesto: come ScriviRicercabile, per il .txt accanto.
func ScriviTesto(percorso, testo string, sovrascrivi bool) error {
	return scriviNuovo(percorso, []byte(testo), sovrascrivi)
}
