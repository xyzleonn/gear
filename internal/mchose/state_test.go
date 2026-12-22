package mchose

import (
	"testing"

	"gear/internal/keyboard"
)

func action(t *testing.T, n string) keyboard.Action {
	a, err := keyboard.ParseAction(n)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestStateChangesOnlyWhatDiffers(t *testing.T) {
	b, err := (boardPort{ace(t)}).read()
	if err != nil {
		t.Fatal(err)
	}
	s := b.State()
	if n, err := b.WithState(s); err != nil || n != b {
		t.Fatal("unveränderter Stand schreibt etwas", err)
	}
	const w, a = 1*keyboard.Cols + 2, keyboard.KeyA
	s.Travel[w] = 800
	s.Rapid[w] = keyboard.Rapid{On: true, Press: 200, Release: 350}
	s.Colors[w] = keyboard.RGB{1, 2, 3}
	s.Light = s.Light.WithEffect(keyboard.EffectCustom).WithBrightness(35)
	n, err := b.WithState(s)
	if err != nil {
		t.Fatal(err)
	}
	if n.Point(22) != 80 || !n.RapidOn(22) || n.Rapid(22) != 20 || n.RapidUp(22) != 35 || n.KeyColor(22) != (keyboard.RGB{1, 2, 3}) || n.Effect() != EffectCustom || n.Brightness() != 35 {
		t.Error("W", n.Point(22), n.Rapid(22), n.RapidUp(22), n.Effect(), n.Brightness())
	}
	if n.State() != s {
		t.Error("liest sich anders zurück")
	}
	// feinere Werte anderer Tasten duerfen nicht gerundet werden
	if [8]byte(n.key(14)) != [8]byte(b.key(14)) {
		t.Error("A wurde angefasst")
	}
	s.Travel[a] = 9999
	if n, err := b.WithState(s); err == nil || n != b {
		t.Error("ungültiger Wert angenommen")
	}
}

func TestStateSpeedStepsAndEffects(t *testing.T) {
	var b Board
	for v := range 5 {
		b = b.WithSpeed(v)
		s := b.State()
		s.Light = s.Light.WithBrightness(9)
		if n, _ := b.WithState(s); n.Speed() != v {
			t.Error("Tempo", v, n.Speed())
		}
		s.Light = s.Light.WithSpeed(s.Light.Speed())
		if v < 4 {
			s.Light = s.Light.WithSpeed(byte(min(int(s.Light.Speed())+64, 255)))
			if n, _ := b.WithState(s); n.Speed() != v+1 {
				t.Error("ein Schritt schneller ab", v, "gibt", n.Speed())
			}
		}
	}
	for i, e := range StateEffects {
		s := b.State()
		s.Light = s.Light.WithEffect(e.ID)
		if n, _ := b.WithState(s); n.Effect() != Effects[i].ID {
			t.Error(e.Name, n.Effect())
		}
	}
}

func TestStateKeymap(t *testing.T) {
	b, err := (boardPort{ace(t)}).read()
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range keyboard.ActionNames() { // hin und zurueck
		a := action(t, n)
		if r, ok := encode(a); ok && decode(r) != a {
			t.Error(n, r)
		}
	}
	if r, _ := encode(action(t, "lauter")); r != [3]byte{48, 0xe9, 0} {
		t.Error("lauter", r)
	}
	if r, _ := encode(action(t, "ralt")); r != [3]byte{16, 0x40, 0} {
		t.Error("ralt", r)
	}
	const caps, q = 2 * keyboard.Cols, 1*keyboard.Cols + 1
	*b.action(12), *b.fn(12) = [3]byte{16, 0, 0x14}, [3]byte{16, 0, 0x14}
	s := b.State()
	if s.Keymap[1][q] != through {
		t.Error("gleiche Belegung mit Fn heißt nicht durchreichen")
	}
	s.Keymap[0][q] = action(t, "x")
	n, err := b.WithState(s)
	if err != nil || *n.action(12) != [3]byte{16, 0, 0x1b} || *n.fn(12) != *n.action(12) {
		t.Error("Q", *n.action(12), *n.fn(12), err)
	}
	s = n.State()
	s.Keymap[1][q] = action(t, "f5")
	if n, err = n.WithState(s); err != nil || *n.fn(12) != [3]byte{16, 0, 0x3e} {
		t.Error("Fn + Q", *n.fn(12), err)
	}
	s = n.State()
	s.Keymap[1][q] = through
	if n, err = n.WithState(s); err != nil || *n.fn(12) != *n.action(12) {
		t.Error("Fn + Q durchreichen", err)
	}
	s.Keymap[0][caps] = action(t, "licht heller")
	if _, err = n.WithState(s); err == nil {
		t.Error("nimmt an, was die Ace nicht kann")
	}
	// SOCD zeigt die Taste dahinter und schuetzt sie
	on, err := b.WithSOCD(true)
	if err != nil {
		t.Fatal(err)
	}
	s = on.State()
	if s.Keymap[0][keyboard.KeyA] != action(t, "a") {
		t.Error("A bei SOCD:", s.Keymap[0][keyboard.KeyA])
	}
	s.Keymap[0][keyboard.KeyA] = action(t, "b")
	if n, err := on.WithState(s); err == nil || n != on {
		t.Error("SOCD-Taste überschrieben")
	}
}
