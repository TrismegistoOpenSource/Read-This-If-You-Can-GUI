// SPDX-License-Identifier: MIT

package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// Il motore è il programma Rust rtiyc-ocr, dentro l'app (Contents/MacOS) accanto a questo eseguibile.
// Modello, lessico e contesto sono dentro l'app (macOS Contents/Resources/rtiyc, Linux usr/share/rtiyc). Senza
// (prove dal sorgente) si usano quelli del materiale di addestramento: <dati>/modelli-lstm/definitivo.bin e
// <dati>/lessico/; <dati> = $RTIYC_DATI, se no ~/Desktop/RTIYC-addestramento. Il motore parte una volta per file (--continuo): modello, lessico e
// contesto si caricano una volta sola e le pagine passano una dopo l'altra.

type rigaMotore struct {
	X       int     `json:"x"`
	Y       int     `json:"y"`
	W       int     `json:"w"`
	H       int     `json:"h"`
	Testo   string  `json:"testo"`
	Fiducia float64 `json:"fiducia"`
}

type uscitaMotore struct {
	Modello   string       `json:"modello"` // versione del modello ("" per un modello senza versione)
	Passo     int64        `json:"passo"`
	Lingua    string       `json:"lingua"`
	Rotazione int          `json:"rotazione"` // gradi in senso orario di cui il motore ha girato la pagina; le righe stanno su quella pagina
	Righe     []rigaMotore `json:"righe"`
}

func percorsoMotore() (string, error) {
	if p := os.Getenv("RTIYC_MOTORE"); p != "" {
		return p, nil
	}
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	nome := "rtiyc-ocr"
	if runtime.GOOS == "windows" {
		nome += ".exe"
	}
	p := filepath.Join(filepath.Dir(exe), nome)
	if _, err := os.Stat(p); err != nil {
		return "", errors.New("motore rtiyc-ocr non trovato accanto al programma")
	}
	return p, nil
}

// incorporati: la cartella con modello e lessico dentro l'app (macOS Resources, AppImage usr/share,
// Windows e cartella Linux accanto all'eseguibile); "" se non c'è.
func incorporati() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	for _, d := range []string{"../Resources/rtiyc", "../share/rtiyc", "rtiyc"} {
		p := filepath.Join(filepath.Dir(exe), filepath.FromSlash(d))
		if _, err := os.Stat(filepath.Join(p, "modello.bin")); err == nil {
			return p
		}
	}
	return ""
}

// cartellaDati: il materiale di addestramento, per le prove fuori dall'app.
func cartellaDati() string {
	if p := os.Getenv("RTIYC_DATI"); p != "" {
		return p
	}
	casa, _ := os.UserHomeDir()
	return filepath.Join(casa, "Desktop", "RTIYC-addestramento")
}

func percorsoModello() (string, error) {
	if p := os.Getenv("RTIYC_MODELLO"); p != "" {
		return p, nil
	}
	if d := incorporati(); d != "" {
		return filepath.Join(d, "modello.bin"), nil
	}
	dir := cartellaDati()
	for _, n := range []string{"modelli-lstm/definitivo.bin", "modelli-lettere/migliore.bin", "modelli-lettere/ultimo.bin"} {
		p := filepath.Join(dir, filepath.FromSlash(n))
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	return "", fmt.Errorf("nessun modello in %s: l'addestramento non ha ancora salvato", dir)
}

// percorsoLessico: il lessico per la correzione 🧠 (costruito da rtiyc-lessico).
func percorsoLessico() (string, error) {
	if p := os.Getenv("RTIYC_LESSICO"); p != "" {
		return p, nil
	}
	p := filepath.Join(cartellaDati(), "lessico", "lessico.txt")
	if d := incorporati(); d != "" {
		p = filepath.Join(d, "lessico.txt")
	}
	if _, err := os.Stat(p); err != nil {
		return "", errors.New("lessico non ancora costruito (" + p + ")")
	}
	return p, nil
}

// sessioneMotore: un rtiyc-ocr --continuo acceso per tutto un file.
type sessioneMotore struct {
	cmd   *exec.Cmd
	in    io.WriteCloser
	out   *bufio.Reader
	errb  *bytes.Buffer
	pensa bool
}

func avviaMotore(ctx context.Context, pensa bool) (*sessioneMotore, error) {
	m, err := percorsoMotore()
	if err != nil {
		return nil, err
	}
	mod, err := percorsoModello()
	if err != nil {
		return nil, err
	}
	args := []string{"--modello", mod, "--continuo"}
	if pensa {
		lx, err := percorsoLessico()
		if err != nil {
			return nil, err
		}
		args = append(args, "--lessico", lx)
	}
	cmd := exec.CommandContext(ctx, m, args...)
	nascondiFinestra(cmd)
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	errb := &bytes.Buffer{}
	cmd.Stderr = errb
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return &sessioneMotore{cmd: cmd, in: in, out: bufio.NewReaderSize(out, 1<<20), errb: errb, pensa: pensa}, nil
}

// leggi: una pagina al motore, una riga di JSON indietro.
func (s *sessioneMotore) leggi(ctx context.Context, img *image.Gray) (uscitaMotore, error) {
	var u uscitaMotore
	w, h := img.Rect.Dx(), img.Rect.Dy()
	b := bufio.NewWriterSize(s.in, 1<<20)
	fmt.Fprintf(b, "P5\n%d %d\n255\n", w, h)
	for y := 0; y < h; y++ {
		b.Write(img.Pix[y*img.Stride : y*img.Stride+w])
	}
	errScrivi := b.Flush()
	riga, err := s.out.ReadBytes('\n')
	if err != nil || errScrivi != nil {
		if ctx.Err() != nil {
			return u, ctx.Err()
		}
		return u, fmt.Errorf("motore: %v %s", errors.Join(errScrivi, err), strings.TrimSpace(s.errb.String()))
	}
	if err := json.Unmarshal(riga, &u); err != nil {
		return u, fmt.Errorf("risposta del motore non valida: %v", err)
	}
	return u, nil
}

// chiudi: fine del file, il motore esce da solo leggendo la fine dell'ingresso.
func (s *sessioneMotore) chiudi() {
	s.in.Close()
	s.cmd.Wait()
}

// infoModello: versione del modello in uso (scritta nel file) e passo dell'addestramento; err non vuoto se non si legge.
func infoModello() (versione string, passo int64, err string) {
	m, e := percorsoMotore()
	if e != nil {
		return "", -1, e.Error()
	}
	mod, e := percorsoModello()
	if e != nil {
		return "", -1, e.Error()
	}
	cmd := exec.Command(m, "--modello", mod, "--info")
	nascondiFinestra(cmd)
	out, e := cmd.Output()
	if e != nil {
		return "", -1, "modello non leggibile"
	}
	var v struct {
		Modello string `json:"modello"`
		Passo   int64  `json:"passo"`
	}
	if json.Unmarshal(out, &v) != nil {
		return "", -1, "modello non leggibile"
	}
	return v.Modello, v.Passo, ""
}
