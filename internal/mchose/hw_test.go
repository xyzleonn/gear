//go:build hardware

package mchose

import (
	"testing"
	"time"

	"gear/internal/keyboard"
)

// Liest alle angesteckten Geraete, aendert je einen Wert und stellt ihn zurueck.
func TestHardware(t *testing.T) {
	begin := time.Now()
	s, err := Read()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("gelesen in %v: Tastatur %t, %d Mäuse", time.Since(begin), s.HasBoard, s.N)
	round := func(name string, n State) {
		t.Helper()
		b := time.Now()
		if err := Apply(n, s); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		took := time.Since(b)
		if err := Apply(s, n); err != nil {
			t.Fatalf("%s zurückstellen: %v", name, err)
		}
		t.Logf("%s ok, %v", name, took)
	}
	if s.HasBoard {
		b := s.Board
		t.Logf("Ace: Platz %d, %s %s %d %%, %d Hz, W %d/%v", b.Profile, b.EffectName(), b.Color(), b.Brightness(), b.Rate(), b.Point(22), b.Rapid(22))
		n := s
		n.Board = b.WithColor(keyboard.RGB{255, 0, 0})
		round("Farbe", n)
		n.Board, _ = b.WithPoint([]int{77}, 200)
		n.Board, _ = n.Board.WithRapid([]int{77}, 50)
		n.Board = n.Board.WithRapidOn([]int{77}, false)
		round("Taste", n)
	}
	for i := range s.N {
		m := s.Mice[i]
		t.Logf("%s %s: Akku %d, %d Hz, Stufe %d von %d, %d DPI", m.Name, m.Version, m.Battery, m.Rate(), m.Active()+1, m.Set.Stages(), m.Set.DPI(m.Active()))
		n := s
		n.Mice[i], _ = m.WithDPI(m.Active(), m.Set.DPI(m.Active())+100)
		round(m.Name+" DPI", n)
		n.Mice[i], _ = m.WithRate(1000)
		round(m.Name+" Rate", n)
	}
	got, err := Read()
	if err != nil {
		t.Fatal(err)
	}
	for i := range got.N { // Akku darf sich aendern
		got.Mice[i].Battery, got.Mice[i].Charging = s.Mice[i].Battery, s.Mice[i].Charging
	}
	if got != s {
		t.Error("Stand am Ende anders als am Anfang")
	}
}
