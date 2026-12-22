//go:build hardware

// Prueft jeden Schreibweg am echten Geraet und stellt danach alles zurueck:
// go test -tags hardware -run Tastatur -v .
package main

import (
	"testing"
	"time"

	"atk/internal/keyboard"
	"atk/internal/mouse"
	"atk/internal/profile"
)

func TestTastatur(t *testing.T) {
	k, err := keyboard.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer k.Close()
	old, err := profile.FromKeyboard(k)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := old.Apply(k); err != nil {
			t.Fatal("ZURÜCKSTELLEN FEHLGESCHLAGEN: ", err)
		}
		now, err := profile.FromKeyboard(k)
		if err != nil || *now != *old {
			t.Fatal("Zustand nach dem Test weicht ab: ", err)
		}
		t.Log("Ausgangszustand vollständig wiederhergestellt")
	}()
	step := func(name string, err error) {
		if err != nil {
			t.Errorf("%s: %v", name, err)
		} else {
			t.Log(name, "ok")
		}
	}
	c := old.Colors
	for i := range c {
		c[i] = keyboard.RGB{byte(i * 3), 0, byte(255 - i*3)}
	}
	step("Tastenfarben", k.SetColors(c))
	l, _ := k.Light()
	step("Effekt", k.SetLight(l.WithEffect(keyboard.EffectCustom)))
	time.Sleep(2 * time.Second)
	tr := old.Travel
	tr[14] += 100 // Entf
	step("Auslösepunkt", k.SetTravel(tr))
	r := old.Rapid
	r[14].Press += 100
	r[14].On = !r[14].On
	step("Rapid Trigger", k.SetRapid(r))
	m := old.Keymap
	m[3][74] = keyboard.Action{} // rechts unten, oberste Ebene
	step("Belegung", k.SetKeymap(m))
}

func TestMaus(t *testing.T) {
	m, err := mouse.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	old, err := m.Settings()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := m.SetSettings(old); err != nil {
			t.Fatal("ZURÜCKSTELLEN FEHLGESCHLAGEN: ", err)
		}
		t.Log("Ausgangszustand vollständig wiederhergestellt")
	}()
	s, _ := old.WithDPI(0, 450)
	s, _ = s.WithLiftOff(1.1)
	s, _ = s.WithRate(500)
	if err := m.SetSettings(s); err != nil {
		t.Fatal(err)
	}
	t.Log("DPI, Lift-off, Abtastrate ok")
}
