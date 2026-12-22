package tui

import (
	"fmt"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"

	"gear/internal/hidraw"
	"gear/internal/keyboard"
	"gear/internal/mchose"
)

// onlyAce: Ace 68 GT und Fierce X, keine RS6 Plus.
func onlyAce(t *testing.T) Model {
	full := withMchose(t)
	full.mc.N = 0
	m := New()
	m.home = false
	n, _ := m.Update(loadedMsg{ms: full.ms, kerr: fmt.Errorf("Tastatur: Gerät 373b:120f %w", hidraw.ErrNotFound), mc: mchoseMsg{paths: "x", state: full.mc}})
	return n.(Model)
}

func TestKeyboardPagesShowAce(t *testing.T) {
	for _, sz := range [][2]int{{80, 24}, {100, 30}, {118, 36}, {200, 60}} {
		m := size(onlyAce(t), sz[0], sz[1])
		for i, want := range []string{"Dauerhaft", "1.0", "Ebene", "", "Abtastrate"} {
			m = press(t, m, string(rune('1'+i)))
			v := m.View().Content
			if strings.Contains(v, "373b") || !strings.Contains(v, want) {
				t.Errorf("%v %s:\n%s", sz, tabs[i], v)
			}
			if w := lipgloss.Width(v); w > sz[0] {
				t.Errorf("%v %s: Breite %d", sz, tabs[i], w)
			}
			b, _ := (screen{Model: m, W: min(sz[0], maxW) - 4, H: min(sz[1], maxH) - 5}).body()
			if h := lipgloss.Height(strings.TrimRight(b, "\n")); h > min(sz[1], maxH)-5 {
				t.Errorf("%v %s: %d Zeilen", sz, tabs[i], h)
			}
		}
		if h := header(m); strings.Contains(h, "RS6") || !strings.Contains(h, "Ace 68 GT") {
			t.Error(h)
		}
	}
}

func TestKeyboardPagesChangeAce(t *testing.T) {
	m := onlyAce(t)
	old := m.mc
	check := func(what string, ok bool) {
		t.Helper()
		if !ok || !m.dirtyMc || m.dirtyKb || m.bad {
			t.Error(what, m.dirtyMc, m.dirtyKb, m.status)
		}
	}
	m = press(t, m, "right")
	check("Effekt", m.mc.Board.EffectName() == "Atmen")
	m = press(t, m, "down", "down", "left")
	check("Helligkeit", m.mc.Board.Brightness() == 95)
	m = press(t, m, "down", "left")
	check("Tempo", m.mc.Board.Speed() == 3)
	m = press(t, m, "down", "right") // Farbthema
	check("Farbthema", m.mc.Board.Effect() == mchose.EffectCustom && m.mc.Board.KeyColor(22) != keyboard.RGB{})
	m = press(t, m, "2", "w", "+")
	check("Auslösepunkt", m.mc.Board.Point(22) == 105 && m.mc.Board.Point(0) == 150)
	m = press(t, m, "r")
	check("Rapid Trigger", m.mc.Board.RapidOn(14) && !m.mc.Board.RapidOn(0))
	m = press(t, m, "5", "down", "right")
	check("Win-Sperre", m.mc.Board.WinLock())
	m = press(t, m, "down", "left")
	check("Abtastrate", m.mc.Board.Rate() == 4000)
	m = press(t, m, "s")
	check("SOCD", m.mc.Board.SOCD())
	for range 20 {
		m = press(t, m, "u")
	}
	if m.mc != old || m.kb.State != old.Board.State() {
		t.Error("u führt nicht zum Anfang zurück")
	}
}

func TestAceKeymapPage(t *testing.T) {
	m := onlyAce(t)
	m = press(t, m, "3", "enter")
	if !m.modal() {
		t.Fatal("keine Auswahl")
	}
	for _, n := range m.list.cats[0].items {
		if strings.HasPrefix(n, "licht") {
			t.Error("bietet an, was die Ace nicht kann:", n)
		}
	}
	m = press(t, m, "f", "1", "3", "enter")
	if m.mc.Board.Map[0][2] != 0x68 && m.mc.Board.Map[0][3*m.slot()+2] != 0x68 {
		t.Error("Belegung kommt nicht an", m.status)
	}
}

// slot ist der Platz der Taste unter dem Cursor auf der Ace.
func (m Model) slot() int { s, _ := mchose.Slot(m.cursor()); return s }

func TestKeyboardPagesFollowPlugging(t *testing.T) {
	m := onlyAce(t)
	m = press(t, m, "right")
	rs6 := ready(t)
	n, _ := m.Update(loadedMsg{kb: rs6.kb, ms: rs6.ms, mc: mchoseMsg{paths: "x", state: m.mc}})
	m = n.(Model)
	if !m.rs6() || m.effect().Name != "Einfarbig" {
		t.Error("RS6 Plus nicht übernommen")
	}
	want := m.kb.State
	if m = press(t, m, "u"); m.kb.State != want {
		t.Error("u schreibt Werte der Ace auf die RS6 Plus")
	}
	m = onlyAce(t)
	n, _ = m.Update(mchoseMsg{}) // Ace abgezogen
	if m = n.(Model); m.kb != nil || !strings.Contains(m.View().Content, "Tastatur nicht angeschlossen") {
		t.Error("abgezogene Ace steht noch da")
	}
}
