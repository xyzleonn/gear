//go:build hardware

package preset

import (
	"fmt"
	"os"
	"testing"

	"gear/internal/mchose"
)

// Wendet FPS auf die Ace 68 GT an und stellt den alten Stand wieder her.
func TestAceHardware(t *testing.T) {
	read := func() (b mchose.Board, err error) {
		err = mchose.ChangeBoard(func(x mchose.Board) (mchose.Board, error) { b = x; return x, nil })
		return
	}
	old, err := read()
	if err != nil {
		t.Fatal(err)
	}
	if f := os.Getenv("SICHERUNG"); f != "" {
		if err := os.WriteFile(f, fmt.Appendf(nil, "Platz %d\nset %x\nkeys %x\nmap %x\npairs %x\ncolors %x\n", old.Profile+1, old.Set, old.Keys, old.Map, old.Pairs, old.Colors), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		if err := mchose.ChangeBoard(func(mchose.Board) (mchose.Board, error) { return old, nil }); err != nil {
			t.Fatal("ZURÜCKSTELLEN FEHLGESCHLAGEN: ", err)
		}
		if now, err := read(); err != nil || now != old {
			t.Fatal("Zustand nach dem Test weicht ab: ", err)
		}
		t.Log("Ausgangszustand vollständig wiederhergestellt")
	})
	if err := mchose.ChangeBoard(func(b mchose.Board) (mchose.Board, error) { return All[0].Ace(b, Default) }); err != nil {
		t.Fatal(err)
	}
	got, err := read()
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range mchose.Keys {
		want := 120
		for _, w := range mchose.WASD {
			if w == s {
				want = 60
			}
		}
		if got.Point(s) != want || got.RapidOn(s) != (want == 60) {
			t.Errorf("Platz %d: %d %t", s, got.Point(s), got.RapidOn(s))
		}
	}
	if got.SOCD() || got.KeyColor(22) != red || got.Effect() != mchose.EffectCustom {
		t.Errorf("SOCD %t, W %s, %s", got.SOCD(), got.KeyColor(22), got.EffectName())
	}
	// je zweimal umschalten, damit beide Richtungen am Geraet waren
	for _, on := range []bool{true, false, true} {
		if err := mchose.ChangeBoard(func(b mchose.Board) (mchose.Board, error) { return b.WithWinLock(on).WithSOCD(on) }); err != nil {
			t.Fatal(err)
		}
		if got, err = read(); err != nil || got.SOCD() != on || got.WinLock() != on {
			t.Errorf("SOCD und Win-Sperre %t: %v", on, err)
		}
	}
}
