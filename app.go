// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"readthisgui/internal/pdf"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

const (
	statoNuovo    = "pronto"
	statoCoda     = "in coda"
	statoLettura  = "in lettura"
	statoFatto    = "fatto"
	statoFermato  = "fermato"
	statoErrore   = "errore"
	maxFileElenco = 2000
)

type paginaRis struct {
	ImgW, ImgH    int
	LargPt, AltPt float64
	Righe         []pdf.RigaTesto
	Errore        string
	Lingua        string // lingua prevalente trovata dal motore (solo con 🧠)
	Rotazione     int    // 0, 90, 180, 270: il motore ha letto la pagina girata così in senso orario
}

type voce struct {
	id         int
	percorso   string
	stato      string
	messaggio  string
	pagine     []paginaRis
	totPagine  int
	testo      string
	modificato bool
	esportato  string // ultimo PDF scritto da noi per questo file
	esportoTxt string // ultimo .txt scritto da noi per questo file
	secondi    float64
	ferma      context.CancelFunc
}

// VoceVista: ciò che vede l'interfaccia.
type VoceVista struct {
	ID         int     `json:"id"`
	Nome       string  `json:"nome"`
	Percorso   string  `json:"percorso"`
	Stato      string  `json:"stato"`
	Messaggio  string  `json:"messaggio"`
	Fatte      int     `json:"fatte"`
	Totale     int     `json:"totale"`
	Righe      int     `json:"righe"`
	Secondi    float64 `json:"secondi"`
	Modificato bool    `json:"modificato"`
	Esportato  string  `json:"esportato"`
	Lingue     string  `json:"lingue"` // per esempio «it» o «it, de»: le lingue delle pagine, la più frequente prima
}

type App struct {
	pensa  bool   // correzione delle parole col lessico
	lingua string // lingua dell’interfaccia, protetta da mu
	ctx    context.Context
	mu     sync.Mutex
	voci   []*voce
	prossi int
	coda   chan int
}

func NewApp() *App {
	return &App{coda: make(chan int, maxFileElenco)}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	runtime.OnFileDrop(ctx, func(_, _ int, percorsi []string) {
		a.AggiungiPercorsi(percorsi)
	})
	go a.lavoratore()
}

func (a *App) vista(v *voce) VoceVista {
	n := 0
	conta := map[string]int{}
	var lingue []string
	for _, p := range v.pagine {
		n += len(p.Righe)
		if p.Lingua != "" {
			if conta[p.Lingua] == 0 {
				lingue = append(lingue, p.Lingua)
			}
			conta[p.Lingua]++
		}
	}
	sort.SliceStable(lingue, func(i, j int) bool { return conta[lingue[i]] > conta[lingue[j]] })
	return VoceVista{ID: v.id, Nome: filepath.Base(v.percorso), Percorso: v.percorso, Stato: v.stato, Messaggio: v.messaggio,
		Fatte: len(v.pagine), Totale: v.totPagine, Righe: n, Secondi: v.secondi, Modificato: v.modificato, Esportato: v.esportato + v.esportoTxt,
		Lingue: strings.Join(lingue, ", ")}
}

// Elenco: i file caricati, nell'ordine in cui sono entrati.
func (a *App) Elenco() []VoceVista {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]VoceVista, 0, len(a.voci))
	for _, v := range a.voci {
		out = append(out, a.vista(v))
	}
	return out
}

func (a *App) avvisa() {
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "elenco", a.Elenco())
	}
}

func (a *App) trova(id int) *voce {
	for _, v := range a.voci {
		if v.id == id {
			return v
		}
	}
	return nil
}

func adatto(p string) bool {
	switch strings.ToLower(filepath.Ext(p)) {
	case ".pdf", ".png", ".jpg", ".jpeg", ".gif":
		return true
	}
	return false
}

// AggiungiPercorsi accetta file e cartelle (dentro le cartelle cerca PDF e immagini).
func (a *App) AggiungiPercorsi(percorsi []string) int {
	var nuovi []string
	for _, p := range percorsi {
		st, err := os.Stat(p)
		if err != nil {
			continue
		}
		if st.IsDir() {
			filepath.WalkDir(p, func(q string, d fs.DirEntry, err error) error {
				if err != nil || len(nuovi) > maxFileElenco {
					return filepath.SkipDir
				}
				if !d.IsDir() && adatto(q) && !strings.HasPrefix(d.Name(), ".") {
					nuovi = append(nuovi, q)
				}
				return nil
			})
		} else if adatto(p) {
			nuovi = append(nuovi, p)
		}
	}
	a.mu.Lock()
	presenti := map[string]bool{}
	for _, v := range a.voci {
		presenti[v.percorso] = true
	}
	n := 0
	for _, p := range nuovi {
		if presenti[p] || len(a.voci) >= maxFileElenco {
			continue
		}
		presenti[p] = true
		a.prossi++
		a.voci = append(a.voci, &voce{id: a.prossi, percorso: p, stato: statoNuovo})
		n++
	}
	a.mu.Unlock()
	a.avvisa()
	return n
}

// Aggiungi apre la finestra di scelta dei file.
func (a *App) Aggiungi() int {
	p, err := runtime.OpenMultipleFilesDialog(a.ctx, runtime.OpenDialogOptions{
		Title:   a.testoUI("Scegli PDF o immagini", "Choose PDFs or images", "Elegir PDF o imágenes"),
		Filters: []runtime.FileFilter{{DisplayName: a.testoUI("PDF e immagini", "PDFs and images", "PDF e imágenes"), Pattern: "*.pdf;*.png;*.jpg;*.jpeg;*.gif"}},
	})
	if err != nil || len(p) == 0 {
		return 0
	}
	return a.AggiungiPercorsi(p)
}

// Avvia mette in coda la lettura di un file (si leggono uno alla volta).
func (a *App) Avvia(id int) {
	a.mu.Lock()
	v := a.trova(id)
	if v == nil || v.stato == statoCoda || v.stato == statoLettura {
		a.mu.Unlock()
		return
	}
	v.stato = statoCoda
	v.messaggio = ""
	a.mu.Unlock()
	a.coda <- id
	a.avvisa()
}

// AvviaTutti mette in coda tutti i file non ancora letti.
func (a *App) AvviaTutti() {
	a.mu.Lock()
	var ids []int
	for _, v := range a.voci {
		if v.stato == statoNuovo || v.stato == statoFermato || v.stato == statoErrore {
			ids = append(ids, v.id)
		}
	}
	a.mu.Unlock()
	for _, id := range ids {
		a.Avvia(id)
	}
}

// Ferma interrompe la lettura in corso (il motore viene chiuso) o toglie il file dalla coda.
func (a *App) Ferma(id int) {
	a.mu.Lock()
	if v := a.trova(id); v != nil {
		if v.ferma != nil {
			v.ferma()
		}
		if v.stato == statoCoda {
			v.stato = statoFermato
		}
	}
	a.mu.Unlock()
	a.avvisa()
}

// Svuota ferma tutto e toglie tutti i file dall'elenco (i file sul disco non si toccano).
func (a *App) Svuota() {
	a.mu.Lock()
	for _, v := range a.voci {
		if v.ferma != nil {
			v.ferma()
		}
	}
	a.voci = nil
	a.mu.Unlock()
	a.avvisa()
}

// Togli toglie un solo file dall'elenco.
func (a *App) Togli(id int) {
	a.mu.Lock()
	for i, v := range a.voci {
		if v.id == id {
			if v.ferma != nil {
				v.ferma()
			}
			a.voci = append(a.voci[:i], a.voci[i+1:]...)
			break
		}
	}
	a.mu.Unlock()
	a.avvisa()
}

func (a *App) lavoratore() {
	for id := range a.coda {
		a.mu.Lock()
		v := a.trova(id)
		if v == nil || v.stato != statoCoda {
			a.mu.Unlock()
			continue
		}
		ctx, ferma := context.WithCancel(a.ctx)
		v.ferma = ferma
		v.stato = statoLettura
		v.pagine = nil
		v.modificato = false
		percorso := v.percorso
		a.mu.Unlock()
		a.avvisa()

		inizio := time.Now()
		err := a.leggiFile(ctx, v, percorso)
		ferma()

		a.mu.Lock()
		v.ferma = nil
		v.secondi = time.Since(inizio).Seconds()
		switch {
		case errors.Is(err, context.Canceled):
			v.stato = statoFermato
			v.messaggio = "fermato"
		case err != nil:
			v.stato = statoErrore
			v.messaggio = err.Error()
		default:
			v.stato = statoFatto
			v.testo = testoDaPagine(v.pagine)
			v.messaggio = ""
		}
		a.mu.Unlock()
		a.avvisa()
		if a.ctx != nil {
			runtime.EventsEmit(a.ctx, "finito", id)
		}
	}
}

// pagine del file come immagini in grigio, una alla volta (non tiene in memoria tutte le immagini).
func caricaPagine(percorso string, ogni func(i, tot int, p pdf.Pagina) error) error {
	b, err := os.ReadFile(percorso)
	if err != nil {
		return err
	}
	if strings.ToLower(filepath.Ext(percorso)) != ".pdf" {
		img, _, err := image.Decode(bytes.NewReader(b))
		if err != nil {
			return fmt.Errorf("immagine non leggibile: %v", err)
		}
		g, err := pdf.InGrigio(img)
		if err != nil {
			return err
		}
		u, err := pdf.ImmagineDaFile(b, img)
		if err != nil {
			return err
		}
		// misura della pagina: si suppone 150 punti per pollice
		w, h := float64(g.Rect.Dx())*72/150, float64(g.Rect.Dy())*72/150
		return ogni(0, 1, pdf.Pagina{Img: g, Uscita: u, LargPt: w, AltPt: h})
	}
	n, err := pdf.NumeroPagine(b)
	if err != nil {
		return fmt.Errorf("PDF non leggibile: %v", err)
	}
	for i := 0; i < n; i++ {
		p, err := pdf.LeggiPagina(b, i)
		if err != nil {
			return err
		}
		if err := ogni(i, n, p); err != nil {
			return err
		}
	}
	return nil
}

func (a *App) leggiFile(ctx context.Context, v *voce, percorso string) error {
	var mot *sessioneMotore
	defer func() {
		if mot != nil {
			mot.chiudi()
		}
	}()
	return caricaPagine(percorso, func(i, tot int, p pdf.Pagina) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		pr := paginaRis{LargPt: p.LargPt, AltPt: p.AltPt, Errore: p.Errore}
		if p.Img != nil {
			pr.ImgW, pr.ImgH = p.Img.Rect.Dx(), p.Img.Rect.Dy()
			a.mu.Lock()
			pensa := a.pensa
			a.mu.Unlock()
			// se 🧠 cambia a metà file il motore riparte con l'altra impostazione
			if mot != nil && mot.pensa != pensa {
				mot.chiudi()
				mot = nil
			}
			if mot == nil {
				var err error
				if mot, err = avviaMotore(ctx, pensa); err != nil {
					return err
				}
			}
			u, err := mot.leggi(ctx, p.Img)
			if err != nil {
				return err
			}
			pr.Lingua = u.Lingua
			pr.Rotazione = u.Rotazione
			for _, r := range u.Righe {
				pr.Righe = append(pr.Righe, pdf.RigaTesto{X: r.X, Y: r.Y, W: r.W, H: r.H, Testo: r.Testo})
			}
		}
		a.mu.Lock()
		v.totPagine = tot
		v.pagine = append(v.pagine, pr)
		v.messaggio = fmt.Sprintf("pagina %d di %d", i+1, tot)
		a.mu.Unlock()
		a.avvisa()
		return nil
	})
}

var reSeparatore = regexp.MustCompile(`^=== Pagina (\d+) ===`)

// testoDaPagine: una riga di testo per riga letta; con più pagine ogni pagina comincia con «=== Pagina N ===».
func testoDaPagine(pp []paginaRis) string {
	var b strings.Builder
	for i, p := range pp {
		if len(pp) > 1 {
			fmt.Fprintf(&b, "=== Pagina %d ===", i+1)
			if p.Errore != "" {
				b.WriteString(" (" + p.Errore + ")")
			}
			b.WriteByte('\n')
		}
		for _, r := range p.Righe {
			b.WriteString(r.Testo)
			b.WriteByte('\n')
		}
	}
	return b.String()
}

// applicaTesto rimette il testo corretto sulle righe: riga i del testo → riga i della pagina.
// Le righe in più si aggiungono all'ultima; quelle mancanti restano vuote.
func applicaTesto(pp []paginaRis, testo string) error {
	righe := strings.Split(strings.TrimRight(testo, "\n"), "\n")
	var perPagina [][]string
	if len(pp) > 1 {
		cur := -1
		for _, r := range righe {
			if m := reSeparatore.FindStringSubmatch(r); m != nil {
				n, _ := strconv.Atoi(m[1])
				if n != cur+2 {
					return fmt.Errorf("le righe «=== Pagina N ===» servono a dividere le pagine: rimettile in ordine (manca la pagina %d)", cur+2)
				}
				cur++
				perPagina = append(perPagina, nil)
				continue
			}
			if cur < 0 {
				return errors.New("il testo deve cominciare con «=== Pagina 1 ===»")
			}
			perPagina[cur] = append(perPagina[cur], r)
		}
		if len(perPagina) != len(pp) {
			return fmt.Errorf("trovate %d pagine su %d: non togliere le righe «=== Pagina N ===»", len(perPagina), len(pp))
		}
	} else {
		perPagina = [][]string{righe}
	}
	for i := range pp {
		rr := pp[i].Righe
		testi := perPagina[i]
		for j := range rr {
			if j < len(testi) {
				rr[j].Testo = strings.TrimSpace(testi[j])
			} else {
				rr[j].Testo = ""
			}
		}
		if len(rr) > 0 && len(testi) > len(rr) {
			rr[len(rr)-1].Testo = strings.TrimSpace(rr[len(rr)-1].Testo + " " + strings.Join(testi[len(rr):], " "))
		}
	}
	return nil
}

// Testo del file (vuoto finché non è stato letto).
func (a *App) Testo(id int) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if v := a.trova(id); v != nil {
		return v.testo
	}
	return ""
}

// SalvaTesto tiene le correzioni; se il PDF era già stato esportato, lo riscrive col testo corretto.
func (a *App) SalvaTesto(id int, testo string) (string, error) {
	a.mu.Lock()
	v := a.trova(id)
	if v == nil || v.stato != statoFatto {
		a.mu.Unlock()
		return "", errors.New("il file non è ancora stato letto")
	}
	copia := make([]paginaRis, len(v.pagine))
	for i, p := range v.pagine {
		copia[i] = p
		copia[i].Righe = append([]pdf.RigaTesto(nil), p.Righe...)
	}
	if err := applicaTesto(copia, testo); err != nil {
		a.mu.Unlock()
		return "", err
	}
	v.pagine = copia
	v.testo = testo
	v.modificato = true
	pdfDest, txtDest := v.esportato, v.esportoTxt
	a.mu.Unlock()
	msg := a.testoUI("Correzioni salvate", "Corrections saved", "Correcciones guardadas")
	if pdfDest != "" || txtDest != "" {
		if err := a.scrivi(id, pdfDest, txtDest, true); err != nil {
			return "", err
		}
		var nomi []string
		for _, d := range []string{pdfDest, txtDest} {
			if d != "" {
				nomi = append(nomi, filepath.Base(d))
			}
		}
		msg = a.testoUI("Correzioni salvate: ", "Corrections saved: ", "Correcciones guardadas: ") + strings.Join(nomi, ", ")
	}
	a.avvisa()
	return msg, nil
}

// scrivi rilegge le immagini dal file originale e scrive il PDF ricercabile (pdfDest) e/o il testo (txtDest);
// una destinazione vuota non si scrive.
func (a *App) scrivi(id int, pdfDest, txtDest string, sovrascrivi bool) error {
	a.mu.Lock()
	v := a.trova(id)
	if v == nil || v.stato != statoFatto {
		a.mu.Unlock()
		return errors.New("il file non è ancora stato letto")
	}
	src := v.percorso
	pagine := append([]paginaRis(nil), v.pagine...)
	testo := v.testo
	a.mu.Unlock()
	s, _ := filepath.Abs(src)
	for _, d := range []string{pdfDest, txtDest} {
		if d, _ := filepath.Abs(d); d != "" && d == s {
			return errors.New("non sovrascrivo il file originale")
		}
	}
	if pdfDest != "" {
		var out []pdf.PaginaUscita
		err := caricaPagine(src, func(i, _ int, p pdf.Pagina) error {
			if i >= len(pagine) {
				return nil
			}
			out = append(out, paginaPerEsporto(p, pagine[i]))
			return nil
		})
		if err != nil {
			return err
		}
		if err := pdf.ScriviRicercabile(pdfDest, out, sovrascrivi); err != nil {
			return err
		}
	}
	if txtDest != "" {
		if err := pdf.ScriviTesto(txtDest, testo, sovrascrivi); err != nil {
			return err
		}
	}
	a.mu.Lock()
	if v := a.trova(id); v != nil {
		v.esportato, v.esportoTxt = pdfDest, txtDest
	}
	a.mu.Unlock()
	return nil
}

// paginaPerEsporto: la pagina che il motore ha letto girata (per esempio una scansione messa di traverso)
// si esporta girata allo stesso modo, così lo strato di testo sta sopra le righe giuste.
// L'immagine non si tocca: si gira solo il modo in cui è messa sulla pagina.
func paginaPerEsporto(p pdf.Pagina, r paginaRis) pdf.PaginaUscita {
	giro := ((r.Rotazione % 360) + 360) % 360
	u := pdf.PaginaUscita{Img: p.Uscita, Giro: giro, LargPt: p.LargPt, AltPt: p.AltPt, Righe: r.Righe}
	if p.Img == nil {
		u.Img = nil
		return u
	}
	u.OcrW, u.OcrH = p.Img.Rect.Dx(), p.Img.Rect.Dy()
	if giro%180 != 0 {
		u.LargPt, u.AltPt = p.AltPt, p.LargPt
		u.OcrW, u.OcrH = u.OcrH, u.OcrW
	}
	return u
}

// Cosa si salva: un PDF si risalva solo come PDF; per un'immagine sceglie l'utente.
const (
	salvaPDF   = "pdf"
	salvaTesto = "txt"
	salvaTutti = "entrambi"
)

func eImmagine(p string) bool { return !strings.EqualFold(filepath.Ext(p), ".pdf") }

// destinazioni: i percorsi da scrivere per quel file e quella scelta ("" = non si scrive).
func destinazioni(src, base, cosa string) (pdfDest, txtDest string, err error) {
	if !eImmagine(src) {
		cosa = salvaPDF
	}
	switch cosa {
	case salvaPDF:
		return base + ".pdf", "", nil
	case salvaTesto:
		return "", base + ".txt", nil
	case salvaTutti:
		return base + ".pdf", base + ".txt", nil
	}
	return "", "", errors.New("scelta di salvataggio sconosciuta")
}

// nomeLibero: <dir>/<base>-ocr (o -ocr-2, -ocr-3…) senza file .pdf né .txt con quel nome.
func nomeLibero(dir, base string) string {
	p := filepath.Join(dir, base+"-ocr")
	for n := 2; n < 1000; n++ {
		_, e1 := os.Lstat(p + ".pdf")
		_, e2 := os.Lstat(p + ".txt")
		if e1 != nil && e2 != nil {
			return p
		}
		p = filepath.Join(dir, fmt.Sprintf("%s-ocr-%d", base, n))
	}
	return p
}

// Esporta chiede dove salvare: per un PDF il PDF ricercabile; per un'immagine ciò che l'utente ha scelto
// (cosa: "pdf", "txt" o "entrambi").
func (a *App) Esporta(id int, cosa string) (string, error) {
	a.mu.Lock()
	v := a.trova(id)
	if v == nil || v.stato != statoFatto {
		a.mu.Unlock()
		return "", errors.New("prima va letto (▶)")
	}
	src := v.percorso
	a.mu.Unlock()
	if !eImmagine(src) {
		cosa = salvaPDF
	}
	base := strings.TrimSuffix(filepath.Base(src), filepath.Ext(src))
	def := nomeLibero(filepath.Dir(src), base)
	est, titolo := ".pdf", a.testoUI("Salva il PDF ricercabile", "Save searchable PDF", "Guardar PDF con búsqueda")
	if cosa == salvaTesto {
		est, titolo = ".txt", a.testoUI("Salva il testo", "Save text", "Guardar texto")
	} else if cosa == salvaTutti {
		titolo = a.testoUI("Salva il PDF ricercabile (il testo va accanto)", "Save searchable PDF (text saved alongside)", "Guardar PDF con búsqueda (texto guardado junto al PDF)")
	}
	dest, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:            titolo,
		DefaultDirectory: filepath.Dir(src),
		DefaultFilename:  filepath.Base(def) + est,
		Filters:          []runtime.FileFilter{{DisplayName: strings.ToUpper(est[1:]), Pattern: "*" + est}},
	})
	if err != nil || dest == "" {
		return "", nil
	}
	if strings.EqualFold(filepath.Ext(dest), est) {
		dest = strings.TrimSuffix(dest, filepath.Ext(dest))
	}
	pdfDest, txtDest, err := destinazioni(src, dest, cosa)
	if err != nil {
		return "", err
	}
	// la finestra di sistema ha già chiesto se sostituire il file scelto; il .txt accanto si sostituisce con lui
	if err := a.scrivi(id, pdfDest, txtDest, true); err != nil {
		return "", err
	}
	a.avvisa()
	var nomi []string
	for _, d := range []string{pdfDest, txtDest} {
		if d != "" {
			nomi = append(nomi, filepath.Base(d))
		}
	}
	return a.testoUI("Salvato: ", "Saved: ", "Guardado: ") + strings.Join(nomi, ", "), nil
}

// SalvaTutti chiede una cartella e ci scrive tutti i file letti (mai sopra file esistenti): i PDF come PDF,
// le immagini secondo la scelta dell'utente (cosa).
func (a *App) SalvaTutti(cosa string) (string, error) {
	a.mu.Lock()
	var ids []int
	var src []string
	for _, v := range a.voci {
		if v.stato == statoFatto {
			ids = append(ids, v.id)
			src = append(src, v.percorso)
		}
	}
	a.mu.Unlock()
	if len(ids) == 0 {
		return "", errors.New("nessun file letto da salvare")
	}
	dir, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{Title: a.testoUI("Cartella dove salvare", "Destination folder", "Carpeta de destino"), CanCreateDirectories: true})
	if err != nil || dir == "" {
		return "", nil
	}
	ok, falliti := 0, []string{}
	for i, id := range ids {
		base := strings.TrimSuffix(filepath.Base(src[i]), filepath.Ext(src[i]))
		pdfDest, txtDest, err := destinazioni(src[i], nomeLibero(dir, base), cosa)
		if err == nil {
			err = a.scrivi(id, pdfDest, txtDest, false)
		}
		if err != nil {
			falliti = append(falliti, base+": "+err.Error())
			continue
		}
		ok++
	}
	a.avvisa()
	msg := fmt.Sprintf(a.testoUI("%d file salvati in %s", "%d files saved to %s", "%d archivos guardados en %s"), ok, dir)
	if len(falliti) > 0 {
		return msg, fmt.Errorf("%s; non salvati: %s", msg, strings.Join(falliti, "; "))
	}
	return msg, nil
}

func (a *App) Copia(testo string) error {
	return runtime.ClipboardSetText(a.ctx, testo)
}

// InfoModello: testo breve per la barra in alto («modello rtiyc 0.1.0»).
func (a *App) InfoModello() string {
	versione, passo, err := infoModello()
	switch {
	case err != "":
		return err
	case versione == "":
		return fmt.Sprintf("modello senza versione (passo %d)", passo)
	}
	return "modello rtiyc " + versione
}

// ImpostaPensa accende o spegne la correzione col lessico (vale per le letture che partono dopo).
func (a *App) ImpostaPensa(si bool) string {
	a.mu.Lock()
	a.pensa = si
	a.mu.Unlock()
	if !si {
		return "correzione col lessico spenta: si scrive solo ciò che legge la rete"
	}
	if _, err := percorsoLessico(); err != nil {
		return err.Error()
	}
	return "correzione col lessico accesa: vale per le prossime letture (▶). IBAN, codici e numeri non si toccano"
}

// Versione del programma.
func (a *App) Versione() string { return versione }
