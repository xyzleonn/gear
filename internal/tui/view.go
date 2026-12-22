package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"atk/internal/keyboard"
)

var (
	accent  = lipgloss.Color("#ff5f87")
	dim     = lipgloss.NewStyle().Foreground(lipgloss.Color("#8a8a8a"))
	title   = lipgloss.NewStyle().Bold(true).Foreground(accent)
	active  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#101010")).Background(accent).Padding(0, 2)
	passive = lipgloss.NewStyle().Padding(0, 2)
	errText = lipgloss.NewStyle().Foreground(lipgloss.Color("#ff5f5f"))
	okText  = lipgloss.NewStyle().Foreground(lipgloss.Color("#87d787"))
	strong  = lipgloss.NewStyle().Bold(true)
)

func (m Model) View() tea.View {
	var b strings.Builder
	b.WriteString(title.Render("ATK") + "  ")
	for i, t := range tabs {
		if i == m.tab {
			b.WriteString(active.Render(t))
		} else {
			b.WriteString(passive.Render(t))
		}
	}
	b.WriteString("\n\n")
	help := ""
	switch m.tab {
	case tabLight:
		b.WriteString(m.viewLight())
		help = "↑↓ wählen  ←→ ändern  Shift grob  Enter Farbe eingeben"
	case tabKeys:
		b.WriteString(m.viewKeys())
		help = "Pfeile bewegen  Leertaste markieren  a alle/keine  f Farbe  b Belegung\n+/- oder t Auslösepunkt  r Rapid Trigger an/aus  R Rapid-Trigger-Wege"
	case tabMouse:
		b.WriteString(m.viewMouse())
		help = "↑↓ wählen  ←→ ändern  Shift grob  Enter DPI eingeben  Leertaste Stufe aktivieren"
	case tabProfiles:
		b.WriteString(m.viewProfiles())
		help = "↑↓ wählen  Enter laden  s aktuellen Stand speichern"
	}
	b.WriteString("\n")
	if m.input != nil {
		b.WriteString(strong.Render(m.input.prompt+": ") + m.input.value + "█   " + dim.Render("Enter übernehmen, Esc abbrechen") + "\n")
	}
	if m.bad {
		b.WriteString(errText.Render(m.status))
	} else {
		b.WriteString(okText.Render(m.status))
	}
	b.WriteString("\n" + dim.Render(help+"\nTab oder 1–4 Bereich  F5 neu lesen  q beenden"))
	v := tea.NewView(lipgloss.NewStyle().Padding(1, 2).Render(b.String()))
	v.AltScreen = true
	v.WindowTitle = "ATK"
	return v
}

func line(sel bool, name, value string) string {
	mark := "  "
	if sel {
		mark = title.Render("▸ ")
	}
	return mark + lipgloss.NewStyle().Width(14).Render(name) + value + "\n"
}

func bar(v, hi int) string {
	n := v * 20 / hi
	return title.Render(strings.Repeat("━", n)) + dim.Render(strings.Repeat("─", 20-n)) + fmt.Sprintf(" %d", v)
}

func missing(err error) string {
	if err == nil {
		return dim.Render("Lese …") + "\n"
	}
	return errText.Render(err.Error()) + "\n" + dim.Render("F5 versucht es noch einmal.") + "\n"
}

func (m Model) viewLight() string {
	if m.kb == nil {
		return missing(m.kerr)
	}
	l := m.kb.light
	e := keyboard.EffectByID(l.Effect())
	c := keyboard.RGB(l.Color())
	color := lipgloss.NewStyle().Background(lipgloss.Color(c.String())).Render("      ") + " " + c.String()
	speed := bar(int(l.Speed()), 255)
	unused := dim.Render("  (bei diesem Effekt ohne Wirkung)")
	if !e.Color {
		color += unused
	}
	if !e.Speed {
		speed += unused
	}
	return m.drawKeyboard(false) + "\n" +
		line(m.row == 0, "Effekt", "‹ "+strong.Render(e.Name)+" ›") +
		line(m.row == 1, "Farbe", color) +
		line(m.row == 2, "Helligkeit", bar(int(l.Brightness()), 100)) +
		line(m.row == 3, "Tempo", speed)
}

// keyColor zeigt bewegte Effekte vereinfacht in der Grundfarbe.
func (m Model) keyColor(k keyboard.Key) keyboard.RGB {
	l := m.kb.light
	c := keyboard.RGB(l.Color())
	switch l.Effect() {
	case 0:
		return keyboard.RGB{38, 38, 38}
	case keyboard.EffectCustom:
		c = m.kb.colors[k.Slot()]
	}
	for i := range c {
		c[i] = byte(38 + (int(c[i])-38)*int(l.Brightness())/100)
	}
	return c
}

func (m Model) drawKeyboard(edit bool) string {
	var b strings.Builder
	for r, row := range keyboard.Layout {
		var top, low strings.Builder
		for i, k := range row {
			c := m.keyColor(k)
			fg := "#ffffff"
			if int(c[0])*299+int(c[1])*587+int(c[2])*114 > 140000 {
				fg = "#101010"
			}
			st := lipgloss.NewStyle().Background(lipgloss.Color(c.String())).Foreground(lipgloss.Color(fg))
			if edit && r == m.kr && i == m.kc {
				st = lipgloss.NewStyle().Reverse(true).Bold(true)
			}
			label, value := k.Label, ""
			if edit {
				value = fmt.Sprintf("%.1f", mm(m.kb.travel[k.Slot()]))
				if m.picked[k.Slot()] {
					value = "●"
				}
			}
			w := k.Width - 1
			top.WriteString(st.Render(fit(label, w)) + " ")
			low.WriteString(st.Render(fit(value, w)) + " ")
		}
		b.WriteString(top.String() + "\n" + low.String() + "\n")
	}
	return b.String()
}

func fit(s string, w int) string {
	r := []rune(s)
	if len(r) > w {
		r = r[:w]
	}
	return string(r) + strings.Repeat(" ", w-len(r))
}

func (m Model) viewKeys() string {
	if m.kb == nil {
		return missing(m.kerr)
	}
	k := m.cursor()
	i := k.Slot()
	rt := m.kb.rapid[i]
	state := "aus"
	if rt.On {
		state = "an"
	}
	n := 0
	for _, v := range m.picked {
		if v {
			n++
		}
	}
	return m.drawKeyboard(true) + "\n" +
		strong.Render(k.Label) + dim.Render(fmt.Sprintf("   %d markiert", n)) + "\n" +
		fmt.Sprintf("Auslösepunkt %.2f mm   Rapid Trigger %s (drücken %.2f / loslassen %.2f mm)\n", mm(m.kb.travel[i]), state, mm(rt.Press), mm(rt.Release)) +
		fmt.Sprintf("Belegung %s   Farbe %s\n", m.kb.keymap[0][i], m.kb.colors[i])
}

func (m Model) viewMouse() string {
	if m.ms == nil {
		return missing(m.merr)
	}
	s, in := m.ms.set, m.ms.info
	name := "Maus"
	if in.CID == 2 && in.MID == 44 {
		name = "ATK Fierce X"
	}
	charge := ""
	if in.Charging {
		charge = ", lädt"
	}
	out := strong.Render(name) + dim.Render(fmt.Sprintf("   Akku %d%%%s   Firmware %s", in.Battery, charge, in.Version)) + "\n\n" +
		line(m.row == 0, "Abtastrate", fmt.Sprintf("‹ %d Hz ›", s.Rate())) +
		line(m.row == 1, "Lift-off", fmt.Sprintf("‹ %.1f mm ›", s.LiftOff())) +
		line(m.row == 2, "DPI-Stufen", fmt.Sprintf("‹ %d ›", s.Stages()))
	for i := range s.Stages() {
		x, y := s.StageDPI(i)
		v := fmt.Sprintf("%5d", x)
		if x != y {
			v += fmt.Sprintf(" (Y %d)", y)
		}
		if i == s.Active() {
			v += okText.Render("  ● aktiv")
		}
		out += line(m.row == 3+i, fmt.Sprintf("Stufe %d", i+1), v)
	}
	return out
}

func (m Model) viewProfiles() string {
	if len(m.profiles) == 0 {
		return dim.Render("Noch keine Profile. s speichert den aktuellen Stand beider Geräte.") + "\n"
	}
	out := ""
	for i, p := range m.profiles {
		out += line(m.row == i, p, "")
	}
	return out
}
