package tui

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"

	"gear/internal/mchose"
)

func header(m Model) string {
	for l := range strings.SplitSeq(m.View().Content, "\n") {
		if strings.Contains(l, "GEAR") {
			return l
		}
	}
	return ""
}

func TestHeaderListsOnlyConnectedDevices(t *testing.T) {
	check := func(name string, m Model, want, not []string) {
		t.Helper()
		h := header(m)
		for _, w := range want {
			if !strings.Contains(h, w) {
				t.Errorf("%s: %s fehlt in %s", name, w, h)
			}
		}
		for _, w := range not {
			if strings.Contains(h, w) {
				t.Errorf("%s: %s steht noch da: %s", name, w, h)
			}
		}
	}
	atk := size(ready(t), 118, 36)
	check("nur ATK", atk, []string{"RS6 Plus", "Fierce X", "40%"}, []string{"Ace"})
	ace := size(withMchose(t), 118, 36)
	ace.kb, ace.mc.N = nil, 0
	check("Ace und Fierce X", ace, []string{"Ace 68 GT", "Fierce X"}, []string{"RS6"})
	ace.ms, ace.mc = nil, mchose.State{}
	check("nichts", ace, []string{"kein Gerät"}, []string{"RS6", "Fierce", "Ace"})
	for _, w := range []int{80, 100, 118, 200} { // alle fuenf auf einmal
		m := size(withMchose(t), w, 36)
		check("alle", m, []string{"RS6 Plus", "Ace 68 GT"}, nil)
		if got := lipgloss.Width(header(m)); got > w {
			t.Errorf("Breite %d statt höchstens %d", got, w)
		}
	}
}

func TestPluggingReloadsOnlyWhenIdle(t *testing.T) {
	m := ready(t)
	n, cmd := m.Update(atkMsg{})
	if !n.(Model).busy || cmd == nil {
		t.Error("liest nicht neu")
	}
	open := press(t, m, "enter") // Effektliste
	if !open.modal() {
		t.Fatal("kein Fenster offen")
	}
	if n, _ := open.Update(atkMsg{}); n.(Model).busy {
		t.Error("liest neu, während ein Fenster offen ist")
	}
	m.dirtyKb = true
	if n, _ := m.Update(atkMsg{}); n.(Model).busy {
		t.Error("verwirft ungespeicherte Änderung")
	}
}
