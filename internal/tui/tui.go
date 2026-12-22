// Package tui ist die Terminal-Oberflaeche.
package tui

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"atk/internal/device"
	"atk/internal/keyboard"
	"atk/internal/mouse"
	"atk/internal/profile"
)

const (
	tabLight = iota
	tabKeys
	tabMouse
	tabProfiles
)

var tabs = []string{"Licht", "Tasten", "Maus", "Profile"}

type kbState struct {
	version string
	light   keyboard.Light
	colors  keyboard.Colors
	travel  keyboard.Travel
	rapid   keyboard.Rapids
	keymap  keyboard.Keymap
	limits  keyboard.Limits
}

type msState struct {
	info mouse.Info
	set  mouse.Settings
}

type loadedMsg struct {
	kb         *kbState
	ms         *msState
	kerr, merr error
}
type flushMsg int
type doneMsg struct {
	err    error
	note   string
	reload bool
}

type input struct {
	prompt, value string
	accept        func(*Model, string) error
}

// Model: Aenderungen landen in pending und werden gebuendelt geschrieben.
type Model struct {
	tab        int
	row        int // Zeile in Licht, Maus, Profile
	kr, kc     int // Cursor auf der Tastatur
	picked     map[int]bool
	kb         *kbState
	ms         *msState
	kerr, merr error
	profiles   []string

	pending  map[string]func() error
	seq      int
	busy     bool
	quitting bool
	input    *input
	status   string
	bad      bool
	load     func() tea.Msg
}

func New() Model {
	return Model{picked: map[int]bool{}, pending: map[string]func() error{}, load: load,
		profiles: profile.List(), busy: true, status: "Lese Geräte …"}
}

func Run() error {
	_, err := tea.NewProgram(New()).Run()
	return err
}

func (m Model) Init() tea.Cmd { return func() tea.Msg { return m.load() } }

func load() tea.Msg {
	var r loadedMsg
	r.kerr = device.Keyboard(func(k *keyboard.Keyboard) error {
		var s kbState
		var e [7]error
		s.version, e[0] = k.Version()
		s.light, e[1] = k.Light()
		s.colors, e[2] = k.Colors()
		s.travel, e[3] = k.Travel()
		s.rapid, e[4] = k.Rapid()
		s.keymap, e[5] = k.Keymap()
		s.limits, e[6] = k.Limits()
		r.kb = &s
		return errors.Join(e[:]...)
	})
	if r.kerr != nil {
		r.kb = nil
	}
	r.merr = device.Mouse(func(d *mouse.Mouse) error {
		var s msState
		var err error
		if s.info, err = d.Info(); err != nil {
			return err
		}
		if s.set, err = d.Settings(); err != nil {
			return err
		}
		r.ms = &s
		return nil
	})
	return r
}

func (m *Model) say(s string)   { m.status, m.bad = s, false }
func (m *Model) fail(err error) { m.status, m.bad = err.Error(), true }

// queue merkt eine Aenderung vor; nur die letzte je Bereich wird geschrieben.
func (m *Model) queue(kind string, delay time.Duration, fn func() error) tea.Cmd {
	m.pending[kind] = fn
	m.seq++
	n := m.seq
	m.say("Ändere …")
	return tea.Tick(delay, func(time.Time) tea.Msg { return flushMsg(n) })
}

func (m *Model) flush() tea.Cmd {
	if m.busy || len(m.pending) == 0 {
		return nil
	}
	jobs := m.pending
	m.pending = map[string]func() error{}
	m.busy = true
	return func() tea.Msg {
		var errs []error
		for _, kind := range []string{"farben", "licht", "travel", "rapid", "keymap", "maus"} {
			if fn := jobs[kind]; fn != nil {
				errs = append(errs, fn())
			}
		}
		return doneMsg{err: errors.Join(errs...), note: "Gespeichert."}
	}
}

func (m *Model) pushLight() tea.Cmd {
	l := m.kb.light
	return m.queue("licht", 150*time.Millisecond, func() error {
		return device.Keyboard(func(k *keyboard.Keyboard) error { return k.SetLight(l) })
	})
}

func (m *Model) pushMouse(s mouse.Settings) tea.Cmd {
	m.ms.set = s
	return m.queue("maus", 500*time.Millisecond, func() error {
		return device.Mouse(func(d *mouse.Mouse) error { return d.SetSettings(s) })
	})
}

func (m *Model) pushTravel() tea.Cmd {
	t := m.kb.travel
	return m.queue("travel", 800*time.Millisecond, func() error {
		return device.Keyboard(func(k *keyboard.Keyboard) error { return k.SetTravel(t) })
	})
}

func (m *Model) pushRapid() tea.Cmd {
	t := m.kb.rapid
	return m.queue("rapid", 800*time.Millisecond, func() error {
		return device.Keyboard(func(k *keyboard.Keyboard) error { return k.SetRapid(t) })
	})
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case loadedMsg:
		m.kb, m.ms, m.kerr, m.merr = msg.kb, msg.ms, msg.kerr, msg.merr
		m.busy = false
		if m.status == "Lese Geräte …" {
			m.say("Bereit.")
		}
		if m.quitting {
			return m, tea.Quit
		}
		return m, nil
	case flushMsg:
		if int(msg) != m.seq {
			return m, nil
		}
		return m, m.flush()
	case doneMsg:
		m.busy = false
		if msg.err != nil {
			// Anzeige und Geraet koennen auseinanderlaufen: neu lesen.
			m.fail(msg.err)
			m.pending = map[string]func() error{}
			m.busy, m.quitting = true, false
			return m, func() tea.Msg { return m.load() }
		}
		m.say(msg.note)
		if msg.reload {
			m.busy = true
			return m, func() tea.Msg { return m.load() }
		}
		if c := m.flush(); c != nil {
			return m, c
		}
		if m.quitting {
			return m, tea.Quit
		}
		return m, nil
	case tea.PasteMsg:
		if m.input != nil {
			m.input.value += strings.TrimSpace(msg.Content)
		}
		return m, nil
	case tea.KeyPressMsg:
		return m.key(msg)
	}
	return m, nil
}

func (m Model) key(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	s := msg.String()
	if s == "ctrl+c" || s == "q" && m.input == nil {
		if m.quitting && s == "ctrl+c" {
			return m, tea.Quit
		}
		// Offene Aenderungen erst fertig schreiben.
		m.quitting = true
		if c := m.flush(); c != nil {
			return m, c
		}
		if m.busy {
			m.say("Schreibe noch fertig …")
			return m, nil
		}
		return m, tea.Quit
	}
	if m.input != nil {
		return m.typeInto(msg)
	}
	switch s {
	case "tab":
		m.tab, m.row = (m.tab+1)%len(tabs), 0
		return m, nil
	case "shift+tab":
		m.tab, m.row = (m.tab+len(tabs)-1)%len(tabs), 0
		return m, nil
	case "1", "2", "3", "4":
		m.tab, m.row = int(s[0]-'1'), 0
		return m, nil
	case "f5":
		if !m.busy && len(m.pending) == 0 {
			m.busy = true
			m.say("Lese Geräte …")
			return m, func() tea.Msg { return m.load() }
		}
		return m, nil
	}
	var c tea.Cmd
	switch m.tab {
	case tabLight:
		c = m.keyLight(s)
	case tabKeys:
		c = m.keyKeys(s)
	case tabMouse:
		c = m.keyMouse(s)
	case tabProfiles:
		c = m.keyProfiles(s)
	}
	return m, c
}

func (m Model) typeInto(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	in := *m.input
	m.input = &in
	switch msg.String() {
	case "esc":
		m.input = nil
	case "backspace":
		if r := []rune(in.value); len(r) > 0 {
			m.input.value = string(r[:len(r)-1])
		}
	case "enter":
		m.input = nil
		before := m.seq
		if err := in.accept(&m, in.value); err != nil {
			m.fail(err)
			m.input = &in
			return m, nil
		}
		if m.seq != before || len(m.pending) > 0 {
			return m, m.flush()
		}
	default:
		m.input.value += msg.Text
	}
	return m, nil
}

func (m *Model) ask(prompt, value string, fn func(*Model, string) error) {
	m.input = &input{prompt, value, fn}
}

func dir(s string) int {
	switch s {
	case "left":
		return -1
	case "right":
		return 1
	case "shift+left":
		return -10
	case "shift+right":
		return 10
	}
	return 0
}

func (m *Model) move(s string, n int) bool {
	switch s {
	case "up":
		m.row = max(m.row-1, 0)
	case "down":
		m.row = max(min(m.row+1, n-1), 0)
	default:
		return false
	}
	return true
}

func stepByte(v byte, d, hi int) byte { return byte(min(max(int(v)+d, 0), hi)) }

func (m *Model) keyLight(s string) tea.Cmd {
	if m.kb == nil || m.move(s, 4) {
		return nil
	}
	l := m.kb.light
	d := dir(s)
	switch m.row {
	case 0:
		if d == 0 {
			return nil
		}
		i := slices.IndexFunc(keyboard.Effects, func(e keyboard.Effect) bool { return e.ID == l.Effect() })
		n := len(keyboard.Effects)
		l = l.WithEffect(keyboard.Effects[((max(i, 0)+min(max(d, -1), 1))%n+n)%n].ID)
	case 1:
		if s == "enter" {
			m.ask("Farbe (Hex)", "", func(m *Model, v string) error {
				c, err := keyboard.ParseColor(v)
				if err == nil {
					m.kb.light = m.kb.light.WithColor(c)
					m.pushLight()
				}
				return err
			})
			return nil
		}
		if d == 0 {
			return nil
		}
		l = l.WithColor(nextColor(l.Color(), d))
	case 2:
		if d == 0 {
			return nil
		}
		l = l.WithBrightness(stepByte(l.Brightness(), clampStep(d, 5, 20), 100))
	case 3:
		if d == 0 {
			return nil
		}
		l = l.WithSpeed(stepByte(l.Speed(), clampStep(d, 5, 25), 255))
	}
	m.kb.light = l
	return m.pushLight()
}

func clampStep(d, small, big int) int {
	switch {
	case d <= -10:
		return -big
	case d < 0:
		return -small
	case d >= 10:
		return big
	}
	return small
}

var palette = []keyboard.RGB{{255, 0, 0}, {255, 90, 0}, {255, 200, 0}, {120, 255, 0}, {0, 255, 60},
	{0, 255, 200}, {0, 150, 255}, {0, 40, 255}, {120, 0, 255}, {255, 0, 200}, {255, 0, 80}, {255, 255, 255}}

func nextColor(c [3]byte, d int) [3]byte {
	i := slices.Index(palette, keyboard.RGB(c))
	n := len(palette)
	if i < 0 {
		if d > 0 {
			return palette[0]
		}
		return palette[n-1]
	}
	return palette[((i+min(max(d, -1), 1))%n+n)%n]
}

func (m Model) cursor() keyboard.Key { return keyboard.Layout[m.kr][m.kc] }

// targets: die markierten Tasten, sonst die unter dem Cursor.
func (m Model) targets() []keyboard.Key {
	var out []keyboard.Key
	for _, row := range keyboard.Layout {
		for _, k := range row {
			if m.picked[k.Slot()] {
				out = append(out, k)
			}
		}
	}
	if len(out) == 0 {
		out = append(out, m.cursor())
	}
	return out
}

func center(row, col int) int {
	x := 0
	for i, k := range keyboard.Layout[row] {
		if i == col {
			return 2*x + k.Width
		}
		x += k.Width
	}
	return 0
}

func (m *Model) moveKey(dr, dc int) {
	if dc != 0 {
		m.kc = min(max(m.kc+dc, 0), len(keyboard.Layout[m.kr])-1)
		return
	}
	r := min(max(m.kr+dr, 0), len(keyboard.Layout)-1)
	at, best := center(m.kr, m.kc), 1<<30
	col := 0
	for i := range keyboard.Layout[r] {
		d := center(r, i) - at
		if d < 0 {
			d = -d
		}
		if d < best {
			best, col = d, i
		}
	}
	m.kr, m.kc = r, col
}

func parseMM(v string) (uint16, error) {
	f, err := strconv.ParseFloat(strings.Replace(strings.TrimSpace(v), ",", ".", 1), 64)
	if err != nil || f < 0 || f > 10 {
		return 0, fmt.Errorf("%q ist kein Wert in mm", v)
	}
	return uint16(f*1000 + 0.5), nil
}

func (m *Model) keyKeys(s string) tea.Cmd {
	switch s {
	case "up":
		m.moveKey(-1, 0)
		return nil
	case "down":
		m.moveKey(1, 0)
		return nil
	case "left":
		m.moveKey(0, -1)
		return nil
	case "right":
		m.moveKey(0, 1)
		return nil
	case "space":
		id := m.cursor().Slot()
		p := map[int]bool{}
		for k, v := range m.picked {
			p[k] = v
		}
		p[id] = !p[id]
		m.picked = p
		return nil
	case "a":
		p := map[int]bool{}
		if !slices.ContainsFunc(m.targets(), func(k keyboard.Key) bool { return m.picked[k.Slot()] }) {
			for _, row := range keyboard.Layout {
				for _, k := range row {
					p[k.Slot()] = true
				}
			}
		}
		m.picked = p
		return nil
	}
	if m.kb == nil {
		return nil
	}
	keys := m.targets()
	cur := m.cursor().Slot()
	lim := m.kb.limits
	switch s {
	case "f":
		m.ask(fmt.Sprintf("Farbe für %d Taste(n) (Hex)", len(keys)), "", func(m *Model, v string) error {
			c, err := keyboard.ParseColor(v)
			if err != nil {
				return err
			}
			for _, k := range keys {
				for _, i := range k.LEDs() {
					m.kb.colors[i] = c
				}
			}
			colors := m.kb.colors
			m.queue("farben", 0, func() error {
				return device.Keyboard(func(k *keyboard.Keyboard) error { return k.SetColors(colors) })
			})
			m.kb.light = m.kb.light.WithEffect(keyboard.EffectCustom)
			m.pushLight()
			return nil
		})
	case "+", "-":
		d := int(max(lim.TravelStep, 50))
		if s == "-" {
			d = -d
		}
		for _, k := range keys {
			i := k.Slot()
			m.kb.travel[i] = uint16(min(max(int(m.kb.travel[i])+d, int(lim.TravelMin)), int(lim.TravelMax)))
		}
		return m.pushTravel()
	case "t":
		m.ask(fmt.Sprintf("Auslösepunkt in mm (%.2f–%.2f)", mm(lim.TravelMin), mm(lim.TravelMax)), "", func(m *Model, v string) error {
			n, err := parseMM(v)
			if err != nil {
				return err
			}
			if n < lim.TravelMin || n > lim.TravelMax {
				return fmt.Errorf("erlaubt sind %.2f–%.2f mm", mm(lim.TravelMin), mm(lim.TravelMax))
			}
			for _, k := range keys {
				m.kb.travel[k.Slot()] = n
			}
			m.pushTravel()
			return nil
		})
	case "r":
		on := !m.kb.rapid[cur].On
		for _, k := range keys {
			m.kb.rapid[k.Slot()].On = on
		}
		return m.pushRapid()
	case "R", "shift+r":
		m.ask(fmt.Sprintf("Rapid Trigger: Drücken/Loslassen in mm (%.2f–%.2f), z. B. 0.3/0.3", mm(lim.RapidMin), mm(lim.RapidMax)), "", func(m *Model, v string) error {
			a, b, two := strings.Cut(v, "/")
			if !two {
				b = a
			}
			press, e1 := parseMM(a)
			release, e2 := parseMM(b)
			if err := errors.Join(e1, e2); err != nil {
				return err
			}
			if min(press, release) < lim.RapidMin || max(press, release) > lim.RapidMax {
				return fmt.Errorf("erlaubt sind %.2f–%.2f mm", mm(lim.RapidMin), mm(lim.RapidMax))
			}
			for _, k := range keys {
				m.kb.rapid[k.Slot()] = keyboard.Rapid{On: true, Press: press, Release: release}
			}
			m.pushRapid()
			return nil
		})
	case "b":
		m.ask(fmt.Sprintf("Neue Belegung für %s (z. B. a, f5, lctrl)", m.cursor().Label), "", func(m *Model, v string) error {
			a, err := keyboard.ParseAction(v)
			if err != nil {
				return err
			}
			m.kb.keymap[0][cur] = a
			km := m.kb.keymap
			m.queue("keymap", 0, func() error {
				return device.Keyboard(func(k *keyboard.Keyboard) error { return k.SetKeymap(km) })
			})
			return nil
		})
	}
	return nil
}

func mm(v uint16) float64 { return float64(v) / 1000 }

// Zeilen im Maus-Tab: 0 Abtastrate, 1 Lift-off, 2 Stufenzahl, ab 3 DPI.
func (m *Model) keyMouse(s string) tea.Cmd {
	if m.ms == nil {
		return nil
	}
	st := m.ms.set
	if m.move(s, 3+st.Stages()) {
		return nil
	}
	d := dir(s)
	var err error
	switch {
	case m.row >= 3 && (s == "enter" || s == "space"):
		i := m.row - 3
		if s == "space" {
			st, err = st.WithActive(i)
			break
		}
		m.ask(fmt.Sprintf("DPI für Stufe %d", i+1), "", func(m *Model, v string) error {
			n, err := strconv.Atoi(strings.TrimSpace(v))
			if err != nil {
				return fmt.Errorf("%q ist keine Zahl", v)
			}
			st, err := m.ms.set.WithDPI(i, n)
			if err == nil {
				m.pushMouse(st)
			}
			return err
		})
		return nil
	case d == 0:
		return nil
	case m.row == 0:
		i := slices.Index(mouse.Rates, st.Rate())
		st, err = st.WithRate(mouse.Rates[min(max(i+min(max(d, -1), 1), 0), len(mouse.Rates)-1)])
	case m.row == 1:
		st, err = st.WithLiftOff(min(max(st.LiftOff()+float64(min(max(d, -1), 1))/10, 0.7), 1.7))
	case m.row == 2:
		st, err = st.WithStages(min(max(st.Stages()+min(max(d, -1), 1), 1), mouse.MaxStages))
	default:
		x, _ := st.StageDPI(m.row - 3)
		st, err = st.WithDPI(m.row-3, min(max(x+clampStep(d, 50, 500), mouse.MinDPI), mouse.MaxDPI))
	}
	if err != nil {
		m.fail(err)
		return nil
	}
	return m.pushMouse(st)
}

func (m *Model) keyProfiles(s string) tea.Cmd {
	if m.move(s, len(m.profiles)) {
		return nil
	}
	switch s {
	case "s":
		if m.busy || len(m.pending) > 0 {
			return nil
		}
		m.ask("Name für das neue Profil", "", func(m *Model, v string) error {
			path, err := profile.Path(strings.TrimSpace(v))
			if err != nil {
				return err
			}
			p, err := device.Capture()
			if p.Keyboard == nil && p.Mouse == nil {
				return err
			}
			if werr := p.Write(path); werr != nil {
				return werr
			}
			m.profiles = profile.List()
			if err != nil {
				m.say("Gespeichert, aber unvollständig: " + err.Error())
			} else {
				m.say("Profil gespeichert.")
			}
			return nil
		})
	case "enter":
		if m.busy || len(m.pending) > 0 || m.row >= len(m.profiles) {
			return nil
		}
		name := m.profiles[m.row]
		m.busy = true
		m.say("Lade " + name + " …")
		return func() tea.Msg {
			path, err := profile.Path(name)
			if err != nil {
				return doneMsg{err: err}
			}
			p, err := profile.Read(path)
			if err == nil {
				err = device.Apply(p)
			}
			return doneMsg{err: err, note: "Profil " + name + " geladen.", reload: true}
		}
	}
	return nil
}
