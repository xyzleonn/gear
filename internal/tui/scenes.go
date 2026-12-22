package tui

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"gear/internal/aura"
	"gear/internal/drives"
	"gear/internal/keyboard"
	"gear/internal/pods"
	"gear/internal/preset"
	"gear/internal/scene"
	"gear/internal/system"
)

// Bereiche SZENEN und ÜBERSICHT.

const same = "nicht ändern"

var podChoices = []struct{ id, name string }{{"", same}, {"aus", "Aus"}, {"anc", "Geräusche unterdrücken"}, {"transparenz", "Transparenz"}, {"adaptiv", "Adaptiv"}}

func podChoice(id string) string {
	for _, c := range podChoices {
		if c.id == id {
			return c.name
		}
	}
	return id
}

func presetName(id string) string {
	if p, ok := preset.ByID(id); ok {
		return p.Name
	}
	return same
}

// saveScenes schreibt erst und uebernimmt dann, damit Anzeige und Datei
// gleich bleiben.
func (m *Model) saveScenes(fn func(*scene.File)) error {
	f := m.scenes
	f.Scenes = slices.Clone(f.Scenes)
	fn(&f)
	if err := f.Save(); err != nil {
		return err
	}
	m.scenes = f
	return nil
}

func (m *Model) keyScenes(s string) tea.Cmd {
	n := len(m.scenes.Scenes)
	if m.scerr != nil || m.move(s, n+2) {
		return nil
	}
	if m.row == n+1 { // Licht folgt der Akzentfarbe
		if s != "enter" && s != "space" && dir(s) == 0 {
			return nil
		}
		if err := m.saveScenes(func(f *scene.File) { f.Follow = !f.Follow }); err != nil {
			m.fail(err)
			return nil
		}
		if !m.scenes.Follow {
			m.say("Das PC-Licht bleibt jetzt, wie du es einstellst.")
			return nil
		}
		return m.long("Setze Akzentfarbe …", "Das PC-Licht folgt jetzt dem Wallpaper.", scene.FollowAccent)
	}
	if s == "+" || m.row == n && s == "enter" {
		m.ask("Name der neuen Szene", "", func(m *Model, v string) error {
			if err := m.saveScenes(func(f *scene.File) { f.Scenes = append(f.Scenes, scene.Scene{Name: strings.TrimSpace(v)}) }); err != nil {
				return err
			}
			m.row = len(m.scenes.Scenes) - 1
			m.say("Angelegt. Mit p, l und k füllen.")
			return nil
		})
		return nil
	}
	if m.row >= n {
		return nil
	}
	i, sc := m.row, m.scenes.Scenes[m.row]
	switch s {
	case "p":
		names := []string{same}
		for _, p := range preset.All {
			names = append(names, p.Name)
		}
		m.choose("Tastatur und Maus", names, presetName(sc.Preset), func(m *Model, v string) error {
			id := ""
			if p, ok := preset.ByID(v); ok {
				id = p.ID
			}
			return m.saveScenes(func(f *scene.File) { f.Scenes[i].Preset = id })
		})
	case "l":
		names := []string{same, "Aus", "Akzentfarbe", "Eigene Farbe …"}
		m.choose("PC-Licht", names, names[map[string]int{"": 0, "aus": 1, "akzent": 2}[sc.Board]], func(m *Model, v string) error {
			k := slices.Index(names, v)
			if k == 3 {
				c := aura.Default.Color
				if strings.HasPrefix(sc.Board, "#") {
					_, _ = fmt.Sscanf(sc.Board, "#%02x%02x%02x", &c[0], &c[1], &c[2])
				}
				m.closeModal()
				m.pick("PC-Licht", c, false, func(m *Model, c keyboard.RGB) error {
					return m.saveScenes(func(f *scene.File) { f.Scenes[i].Board = c.String() })
				})
				return nil
			}
			return m.saveScenes(func(f *scene.File) { f.Scenes[i].Board = []string{"", "aus", "akzent"}[k] })
		})
	case "k":
		var names []string
		for _, c := range podChoices {
			names = append(names, c.name)
		}
		m.choose("Kopfhörer", names, podChoice(sc.Pods), func(m *Model, v string) error {
			return m.saveScenes(func(f *scene.File) { f.Scenes[i].Pods = podChoices[slices.Index(names, v)].id })
		})
	case "x", "delete":
		m.confirm = &confirm{"Szene „" + sc.Name + "“ löschen?", func(m *Model) error {
			return m.saveScenes(func(f *scene.File) { f.Scenes = slices.Delete(f.Scenes, i, i+1) })
		}}
	case "enter":
		if m.busy || m.dirtyKb || m.dirtyMs || m.dirtyBd || m.dirtyMc {
			m.say("Einen Moment, bin noch beschäftigt …")
			return nil
		}
		m.undo = append(m.undo, m.snap())
		m.busy = true
		m.say("Stelle um auf " + sc.Name + " …")
		var set func(pods.Mode) error
		if m.link.s != nil {
			set = m.link.s.Set
		}
		return func() tea.Msg {
			missing, err := sc.Apply(set)
			note := "Szene " + sc.Name + " ist an."
			if len(missing) > 0 {
				note += " Aber: " + strings.Join(missing, ", ")
			}
			return doneMsg{err: err, note: note, reload: true}
		}
	}
	return nil
}

// long fuehrt fn im Hintergrund aus und liest danach neu.
func (m *Model) long(now, done string, fn func() error) tea.Cmd {
	if m.busy {
		m.say("Einen Moment, bin noch beschäftigt …")
		return nil
	}
	m.busy = true
	m.say(now)
	return func() tea.Msg { return doneMsg{err: fn(), note: done, reload: true} }
}

func (s screen) viewScenes() (string, string) {
	if s.scerr != nil {
		return "\n  " + alarm.Render(ansi.Wordwrap(s.scerr.Error(), s.W-4, " ")), "Esc Start"
	}
	if s.modal() {
		return s.under("", "", "")
	}
	help := "Enter an · p Preset · l PC-Licht · k Kopfhörer · + neu · x löschen"
	sel := func(i int, text string) string {
		if i == s.Model.row {
			return s.zones.mark(fmt.Sprint("row:", i), s.acc.Render("▌ ")+strong.Render(text))
		}
		return s.zones.mark(fmt.Sprint("row:", i), "  "+plain.Render(text))
	}
	n := len(s.scenes.Scenes)
	out := []string{"  " + dim.Render(pad("Name", 17)+pad("Tastatur und Maus", 21)+pad("PC-Licht", 14)+"Kopfhörer")}
	from, to := window(n, min(s.Model.row, max(n-1, 0)), s.H-5)
	for i := from; i < to; i++ {
		sc := s.scenes.Scenes[i]
		light := dim.Render(same)
		switch {
		case sc.Board == "aus":
			light = plain.Render("Aus")
		case sc.Board == "akzent":
			light = plain.Render("Akzentfarbe")
		case sc.Board != "":
			var c keyboard.RGB
			_, _ = fmt.Sscanf(sc.Board, "#%02x%02x%02x", &c[0], &c[1], &c[2])
			light = swatch(c, 3) + plain.Render(" "+sc.Board)
		}
		tone := func(v string) string {
			if v == same {
				return dim.Render(v)
			}
			return plain.Render(v)
		}
		out = append(out, sel(i, pad(sc.Name, 17))+pad(tone(presetName(sc.Preset)), 21)+pad(light, 14)+pad(tone(podChoice(sc.Pods)), s.W-54))
	}
	out = append(out, sel(n, "+ Neue Szene"), "",
		sel(n+1, pad("PC-Licht folgt dem Wallpaper", 31))+s.toggle(s.scenes.Follow))
	return strings.Join(out, "\n"), help
}

// ---- Übersicht

type systemMsg struct {
	temps []system.Temp
	audio system.Audio
	aerr  error
}

func readSystem() tea.Msg {
	var m systemMsg
	m.audio, m.aerr = system.ReadAudio()
	m.temps = system.Temps()
	return m
}

func (m *Model) keyOverview(s string) tea.Cmd {
	a := &m.sys.audio
	if m.sys.aerr != nil {
		return nil
	}
	switch d := dir(s); {
	case d != 0:
		a.Volume = min(max(a.Volume+clampStep(d, 5, 20), 0), 100)
		if err := system.SetVolume(a.Volume); err != nil {
			m.fail(err)
		}
	case s == "m":
		if err := system.ToggleMute(); err != nil {
			m.fail(err)
			return nil
		}
		a.Muted = !a.Muted
	}
	return nil
}

func (s screen) viewOverview() (string, string) {
	line := func(name, state string) string { return "  " + plain.Render(pad(name, 14)) + state }
	out := []string{}
	for _, e := range s.entries() {
		switch e.tab {
		case tabTrigger, tabMouse, tabMchose, tabBoard, tabPods:
			out = append(out, line(e.name, e.state(s)))
		case tabDrives:
			out = append(out, line(e.name, e.state(s)))
			for _, x := range s.slots() {
				if x.vol != nil && len(x.vol.Mounts) > 0 {
					name := x.vol.Label
					if name == "" {
						name = x.drive.Name
					}
					out = append(out, line("", dim.Render(pad(name, min(ansi.StringWidth(name), 24))+fmt.Sprintf("  %s frei", drives.Size(max(x.vol.Size-x.vol.Used, 0))))))
				}
			}
		}
	}
	a := s.sys.audio
	ton := dim.Render("lese …")
	switch {
	case s.sys.aerr != nil:
		ton = dim.Render(s.sys.aerr.Error())
	case a.Name != "":
		n := a.Volume / 10
		st := s.acc
		word := fmt.Sprintf(" %d %%", a.Volume)
		if a.Muted {
			st, word = dim, " stumm"
		}
		ton = good.Render("● ") + plain.Render(a.Name) + "  " + s.acc.Render("‹ ") + st.Render(strings.Repeat("━", min(n, 10))) + faint.Render(strings.Repeat("━", 10-min(n, 10))) + s.acc.Render(" ›") + plain.Render(word)
	}
	if len(out) > s.H-6 {
		out = out[:s.H-6]
	}
	out = append(out, line("Ton", ton), "", s.acc.Bold(true).Render("TEMPERATUREN"))
	var temps []string
	for _, t := range s.sys.temps {
		st := good
		if t.C >= 85 {
			st = alarm
		} else if t.C >= 70 {
			st = amber
		}
		temps = append(temps, plain.Render(t.Name)+" "+st.Render(fmt.Sprintf("%d °C", t.C)))
	}
	if len(temps) == 0 {
		temps = []string{dim.Render("lese …")}
	}
	out = append(out, "  "+strings.Join(temps, faint.Render("  ·  ")))
	return strings.Join(out, "\n"), "←→ Lautstärke · m stumm · Esc Start"
}
