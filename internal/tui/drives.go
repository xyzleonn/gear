package tui

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"gear/internal/drives"
)

// Bereich LAUFWERKE: USB-Sticks und Speicherkarten.

type drivesMsg struct {
	list []drives.Drive
	err  error
}
type drivesTick struct{}

func listDrives() tea.Msg {
	l, err := drives.List()
	return drivesMsg{l, err}
}

// watchDrives sieht regelmaessig nach, ob etwas ein- oder abgesteckt wurde.
func watchDrives() tea.Cmd {
	return tea.Tick(2*time.Second, func(time.Time) tea.Msg { return drivesTick{} })
}

// slot ist eine waehlbare Zeile; vol ist nil, wenn nichts Lesbares da ist.
type slot struct {
	drive drives.Drive
	vol   *drives.Volume
}

func (m Model) slots() []slot {
	var out []slot
	for _, d := range m.drives {
		if len(d.Volumes) == 0 {
			out = append(out, slot{d, nil})
		}
		for i := range d.Volumes {
			out = append(out, slot{d, &d.Volumes[i]})
		}
	}
	return out
}

func (m *Model) keyDrives(s string) tea.Cmd {
	all := m.slots()
	if len(all) == 0 || m.move(s, len(all)) {
		return nil
	}
	m.row = min(m.row, len(all)-1)
	at := all[m.row]
	if s != "enter" && s != "a" {
		return nil
	}
	if m.busy {
		m.say("Einen Moment, bin noch beschäftigt …")
		return nil
	}
	if s == "enter" {
		if at.vol == nil {
			m.say("Hier gibt es nichts zum Einhängen.")
			return nil
		}
		m.busy = true
		m.say("Hänge ein …")
		return func() tea.Msg {
			dir, err := drives.Mount(*at.vol)
			return doneMsg{err: err, note: "Eingehängt unter " + dir}
		}
	}
	m.busy = true
	m.say("Schreibe fertig und werfe aus, noch nicht abziehen …")
	return func() tea.Msg {
		return doneMsg{err: drives.Eject(at.drive), note: at.drive.Name + " kann jetzt abgezogen werden."}
	}
}

func (s screen) viewDrives() (string, string) {
	help := "↑↓ wählen · Enter einhängen · a auswerfen · Esc Start"
	if s.derr != nil {
		return "\n  " + alarm.Render(s.derr.Error()), help
	}
	all := s.slots()
	if len(all) == 0 {
		return "\n  " + plain.Render("Nichts eingesteckt.") + "\n  " + dim.Render("USB-Sticks und Speicherkarten erscheinen hier von selbst."), help
	}
	row := min(s.Model.row, len(all)-1)
	var out []string
	focus := 0
	for i, x := range all {
		if i == 0 || all[i-1].drive.Path != x.drive.Path {
			if i > 0 {
				out = append(out, "")
			}
			size := ""
			if x.drive.Size > 0 {
				size = "  " + drives.Size(x.drive.Size)
			}
			out = append(out, s.acc.Bold(true).Render(x.drive.Name)+dim.Render(size))
		}
		mark, st := "  ", plain
		if i == row {
			mark, st, focus = s.acc.Render("▌ "), strong, len(out)
		}
		id := fmt.Sprint("row:", i)
		if x.vol == nil {
			why := "kein lesbarer Inhalt"
			if x.drive.Size == 0 {
				why = "leer oder schon ausgeworfen, zum Benutzen neu einstecken"
			}
			out = append(out, s.zones.mark(id, mark+st.Render(why)))
			continue
		}
		v := *x.vol
		name := v.Label
		if name == "" {
			name = "ohne Namen"
		}
		state := dim.Render(drives.Size(v.Size) + ", nicht eingehängt")
		where := ""
		switch {
		case len(v.Mounts) > 0:
			pct := int(v.Used * 100 / max(v.Size, 1))
			n := min((pct+5)/10, 10)
			state = s.acc.Render(strings.Repeat("━", n)) + faint.Render(strings.Repeat("━", 10-n)) +
				plain.Render(fmt.Sprintf(" %s von %s", drives.Size(v.Used), drives.Size(v.Size)))
			where = "    " + dim.Render(v.Mounts[0])
		case v.Encrypted && v.Opened == "":
			state = amber.Render("verschlüsselt")
		case v.FS == "":
			state = dim.Render("kein lesbares Dateisystem")
		}
		line := s.zones.mark(id, mark+st.Render(pad(name, 20))+" "+dim.Render(pad(v.FS, 7))+" "+state)
		if len(v.Mounts) == 0 && v.FS != "" && !(v.Encrypted && v.Opened == "") {
			line += "  " + s.zones.mark(fmt.Sprint("mount:", i), s.acc.Render("[einhängen]"))
		} else if len(v.Mounts) > 0 {
			line += "  " + s.zones.mark(fmt.Sprint("eject:", i), s.acc.Render("[auswerfen]"))
		}
		out = append(out, ansi.Truncate(line, s.W, "…"))
		if where != "" {
			out = append(out, ansi.Truncate(where, s.W, "…"))
		}
	}
	from, to := window(len(out), focus, s.H)
	return strings.Join(out[from:to], "\n"), help
}
