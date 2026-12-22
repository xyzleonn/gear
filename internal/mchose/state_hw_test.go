//go:build hardware

package mchose

import (
	"testing"

	"gear/internal/keyboard"
)

// Aendert an der Ace 68 GT je einen Wert der Tastatur-Bereiche und stellt den
// alten Stand wieder her.
func TestStateHardware(t *testing.T) {
	read := func() (b Board, err error) {
		err = ChangeBoard(func(x Board) (Board, error) { b = x; return x, nil })
		return
	}
	old, err := read()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := ChangeBoard(func(Board) (Board, error) { return old, nil }); err != nil {
			t.Fatal("ZURÜCKSTELLEN FEHLGESCHLAGEN: ", err)
		}
		if now, err := read(); err != nil || now != old {
			t.Fatal("Zustand nach dem Test weicht ab: ", err)
		}
		t.Log("Ausgangszustand vollständig wiederhergestellt")
	})
	const p, ins = 1*keyboard.Cols + 10, 1*keyboard.Cols + 14
	s := old.State()
	s.Light = s.Light.WithEffect(keyboard.EffectCustom).WithBrightness(50)
	s.Colors[p] = keyboard.RGB{0, 210, 255}
	s.Travel[p] = 1400
	s.Rapid[p] = keyboard.Rapid{On: true, Press: 300, Release: 450}
	s.Keymap[0][ins], _ = keyboard.ParseAction("lauter")
	s.Keymap[1][ins], _ = keyboard.ParseAction("f13")
	if err := ChangeBoard(func(b Board) (Board, error) { return b.WithState(s) }); err != nil {
		t.Fatal(err)
	}
	if got, err := read(); err != nil || got.State() != s {
		t.Error("liest sich anders zurück", err)
	}
}
