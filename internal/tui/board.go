package tui

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"gear/internal/aura"
	"gear/internal/device"
	"gear/internal/keyboard"
)

// Bereich BOARD: Licht am Mainboard. Nur sichtbar, wenn es eins gibt.

func boardEffects() []string {
	var out []string
	for _, e := range aura.Effects {
		out = append(out, e.Name)
	}
	return out
}

func (m *Model) keyPC(s string) tea.Cmd {
	if m.board == nil || m.move(s, 4) {
		return nil
	}
	d := dir(s)
	l := m.board
	i := max(slices.IndexFunc(aura.Effects, func(e aura.Effect) bool { return e.ID == l.Effect }), 0)
	switch {
	case m.row == 0 && d != 0:
		n := len(aura.Effects)
		l.Effect = aura.Effects[((i+one(d))%n+n)%n].ID
	case m.row == 0 && s == "enter":
		m.choose("Effekt", boardEffects(), aura.Effects[i].Name, func(m *Model, v string) error {
			m.board.Effect = aura.Effects[slices.Index(boardEffects(), v)].ID
			return nil
		})
	case m.row == 1 && d != 0:
		h, sat, v := toHSV(l.Color)
		if sat < 0.05 {
			sat, v = 1, 1
		}
		l.Color = hsv(frac(h+float64(clampStep(d, 1, 8))/72), sat, v)
	case m.row == 1 && s == "enter":
		m.pick("Farbe", l.Color, false, func(m *Model, c keyboard.RGB) error {
			m.board.Color = c
			if !aura.EffectByID(m.board.Effect).Color {
				m.board.Effect = 1
			}
			return nil
		})
	case m.row == 2 && d != 0:
		l.Brightness = stepByte(l.Brightness, clampStep(d, 5, 20), 100)
	case m.row == 3 && s == "enter":
		if m.busy || m.dirtyBd {
			m.say("Einen Moment, schreibe noch …")
			return nil
		}
		m.busy = true
		m.say("Speichere …")
		want := *l
		return func() tea.Msg {
			return doneMsg{err: device.SaveBoard(want), note: "Im Mainboard gespeichert, bleibt auch ohne Strom."}
		}
	}
	return nil
}

func (s screen) viewBoard() (string, string) {
	if s.board == nil {
		return s.missing(nil)
	}
	l := *s.board
	e := aura.EffectByID(l.Effect)
	note := ""
	if !e.Color {
		note = dim.Render("  ohne Wirkung")
	}
	controls := strings.Join([]string{
		s.acc.Bold(true).Render("LICHT IM PC"), "",
		s.row(0, "Effekt", s.arrows(0, e.Name)),
		s.row(1, "Farbe", swatch(l.Color, 6)+plain.Render(" "+l.Color.String())+note),
		s.row(2, "Helligkeit", s.bar(2, int(l.Brightness), 100, 20, !e.Color)+note),
		s.row(3, "Im Mainboard speichern", dim.Render("Enter")),
		"",
		"  " + dim.Render("Änderungen wirken sofort und halten, bis der Strom weg ist."),
		"  " + dim.Render("Speichern macht sie dauerhaft, auch für den nächsten Start."),
		"",
		"  " + dim.Render("Das Mainboard verrät seine Farbe nicht. Hier steht, was gear"),
		"  " + dim.Render("zuletzt eingestellt hat."),
	}, "\n")
	return s.under("", controls, "↑↓ wählen · ←→ ändern · Enter öffnen · u zurück · Esc Start")
}
