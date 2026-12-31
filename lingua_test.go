// SPDX-License-Identifier: MIT
package main

import "testing"

func TestLinguaInterfaccia(t *testing.T) {
	a := NewApp()
	for _, c := range []struct{ lingua, atteso string }{{"it", "italiano"}, {"en", "english"}, {"es", "español"}, {"fr", "italiano"}} {
		a.ImpostaLingua(c.lingua)
		if got := a.testoUI("italiano", "english", "español"); got != c.atteso {
			t.Fatalf("lingua %s: %q, atteso %q", c.lingua, got, c.atteso)
		}
	}
}
