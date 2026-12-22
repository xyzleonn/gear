// Package tui ist die Terminal-Oberflaeche.
package tui

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"atk/internal/device"
	"atk/internal/keyboard"
	"atk/internal/mouse"
	"atk/internal/preset"
	"atk/internal/profile"
)

const (
	tabLight = iota
	tabKeys
	tabMouse
	tabExtras
	tabPresets
	tabProfiles
)

var tabs = []string{"Licht", "Tasten", "Maus", "Extras", "Presets", "Profile"}

const (
	frameTime = 90 * time.Millisecond
	maxUndo   = 100
)

type kbState struct {
	keyboard.State
	version string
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
type mouseMsg struct {
	ms  *msState
	err error
}
type retryMsg struct{}
type flushMsg int
type tickMsg struct{}
type doneMsg struct {
	err    error
	note   string
	reload bool
	// geschriebener Stand, nil: Geraet war nicht beteiligt
	kb *keyboard.State
	ms *mouse.Settings
}

// snapshot ist der Stand vor einer Aenderung.
type snapshot struct {
	kb    *keyboard.State
	ms    *mouse.Settings
	group string
	at    time.Time
}

// Model: Handler aendern nur kb und ms. change bemerkt den Unterschied,
// merkt sich den alten Stand und schreibt gebuendelt.
type Model struct {
	w, h       int
	tab, row   int
	kr, kc     int // Cursor auf der Tastatur
	layer      int // 0 Hauptebene, 1 Fn
	picked     map[int]bool
	parts      preset.Part
	theme      int
	kb         *kbState
	ms         *msState
	kerr, merr error
	profiles   []string

	synced           *keyboard.State // zuletzt am Geraet bestaetigt
	dirtyKb, dirtyMs bool
	undo             []snapshot
	seq              int
	busy             bool
	quitting         bool

	input   *input
	picker  *picker
	list    *list
	confirm *confirm
	help    bool

	status  string
	bad     bool
	frame   int
	ticking bool
	blurred bool
	zones   *zones
	load    func() tea.Msg
}

const reading = "Lese Geräte …"

func New() Model {
	return Model{w: 80, h: 24, picked: map[int]bool{}, parts: preset.Default, theme: -1, load: load,
		zones: &zones{}, profiles: profile.List(), busy: true, status: reading}
}

func Run() error {
	_, err := tea.NewProgram(New()).Run()
	return err
}

func (m Model) Init() tea.Cmd { return m.reload() }

func (m Model) reload() tea.Cmd { return func() tea.Msg { return m.load() } }

func load() tea.Msg {
	var r loadedMsg
	r.kerr = device.Keyboard(func(k *keyboard.Keyboard) error {
		var s kbState
		var e [3]error
		s.version, e[0] = k.Version()
		s.State, e[1] = k.State()
		s.limits, e[2] = k.Limits()
		r.kb = &s
		return errors.Join(e[:]...)
	})
	if r.kerr != nil {
		r.kb = nil
	}
	ms := loadMouse()
	r.ms, r.merr = ms.ms, ms.err
	return r
}

func loadMouse() mouseMsg {
	var r mouseMsg
	r.err = device.Mouse(func(d *mouse.Mouse) error {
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

// retry wartet auf eine schlafende Maus. Die Frage beantwortet der Dongle,
// die Maus wird davon nicht geweckt.
func (m Model) retry() tea.Cmd {
	if !errors.Is(m.merr, mouse.ErrAsleep) {
		return nil
	}
	return tea.Tick(3*time.Second, func(time.Time) tea.Msg { return retryMsg{} })
}

func (m *Model) say(s string)   { m.status, m.bad = s, false }
func (m *Model) fail(err error) { m.status, m.bad = err.Error(), true }

func (m *Model) snap() snapshot {
	var s snapshot
	if m.kb != nil {
		k := m.kb.State
		s.kb = &k
	}
	if m.ms != nil {
		x := m.ms.set
		s.ms = &x
	}
	return s
}

// change fuehrt fn aus und plant das Schreiben, wenn sich Werte geaendert
// haben. Schnelle Schritte derselben Gruppe sind ein Rueckgaengig-Schritt.
func (m *Model) change(group string, fn func()) tea.Cmd {
	old := m.snap()
	fn()
	kb := old.kb != nil && m.kb != nil && *old.kb != m.kb.State
	ms := old.ms != nil && m.ms != nil && *old.ms != m.ms.set
	if !kb && !ms {
		return nil
	}
	if group != "" {
		old.group, old.at = group, time.Now()
		n := len(m.undo)
		if n > 0 && m.undo[n-1].group == group && time.Since(m.undo[n-1].at) < time.Second {
			m.undo[n-1].at = old.at
		} else {
			m.undo = append(slices.Clone(m.undo[max(0, n-maxUndo+1):]), old)
		}
	}
	m.dirtyKb, m.dirtyMs = m.dirtyKb || kb, m.dirtyMs || ms
	m.seq++
	n := m.seq
	if !m.bad {
		m.say("Ändere …")
	}
	delay := 600 * time.Millisecond
	if kb && !ms && old.kb.Light != m.kb.Light {
		delay = 150 * time.Millisecond
	}
	return tea.Tick(delay, func(time.Time) tea.Msg { return flushMsg(n) })
}

func (m *Model) undoLast() {
	n := len(m.undo)
	if n == 0 {
		m.say("Nichts zum Zurücknehmen.")
		return
	}
	s := m.undo[n-1]
	m.undo = m.undo[:n-1]
	if s.kb != nil && m.kb != nil {
		m.kb.State = *s.kb
	}
	if s.ms != nil && m.ms != nil {
		m.ms.set = *s.ms
	}
	m.theme = -1
}

func (m *Model) flush() tea.Cmd {
	if m.busy || !m.dirtyKb && !m.dirtyMs {
		return nil
	}
	var d doneMsg
	d.note = "Gespeichert.  u nimmt es zurück"
	var base keyboard.State
	if m.dirtyKb && m.kb != nil && m.synced != nil {
		s := m.kb.State
		d.kb, base = &s, *m.synced
	}
	if m.dirtyMs && m.ms != nil {
		s := m.ms.set
		d.ms = &s
	}
	m.dirtyKb, m.dirtyMs, m.busy = false, false, true
	return func() tea.Msg {
		var e1, e2 error
		if d.kb != nil {
			*d.kb, e1 = device.ApplyKeyboard(*d.kb, base)
		}
		if d.ms != nil {
			e2 = device.ApplyMouse(*d.ms)
		}
		d.err = errors.Join(e1, e2)
		return d
	}
}

func (m Model) animating() bool {
	return m.tab == tabLight && m.kb != nil && !m.help && !m.blurred && m.picker == nil && moving(m.kb.Light.Effect())
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	n, c := m.update(msg)
	if n.animating() && !n.ticking && !n.quitting {
		n.ticking = true
		c = tea.Batch(c, tea.Tick(frameTime, func(time.Time) tea.Msg { return tickMsg{} }))
	}
	return n, c
}

func (m Model) update(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
	case tea.FocusMsg:
		m.blurred = false
	case tea.BlurMsg:
		m.blurred = true
	case tickMsg:
		m.ticking = false
		m.frame++
	case loadedMsg:
		m.kb, m.ms, m.kerr, m.merr = msg.kb, msg.ms, msg.kerr, msg.merr
		m.synced, m.dirtyKb, m.dirtyMs = nil, false, false
		if m.kb != nil {
			s := m.kb.State
			m.synced = &s
		}
		m.busy = false
		if m.status == reading {
			m.say("Bereit.")
		}
		if m.quitting {
			return m, tea.Quit
		}
		return m, m.retry()
	case retryMsg:
		if m.ms != nil || m.busy {
			return m, m.retry()
		}
		return m, func() tea.Msg { return loadMouse() }
	case mouseMsg:
		if m.ms == nil {
			m.ms, m.merr = msg.ms, msg.err
		}
		return m, m.retry()
	case flushMsg:
		if int(msg) == m.seq {
			return m, m.flush()
		}
	case doneMsg:
		m.busy = false
		if msg.err != nil {
			// Anzeige und Geraet koennen auseinanderlaufen: neu lesen.
			m.fail(msg.err)
			m.busy, m.quitting = true, false
			return m, m.reload()
		}
		if msg.kb != nil {
			m.synced = msg.kb
			if m.kb != nil && m.kb.Pairs == msg.kb.Pairs {
				m.kb.State = m.kb.KeepLocked(*msg.kb)
			}
		}
		if !m.bad { // eine Warnung bleibt bis zum naechsten Tastendruck stehen
			m.say(msg.note)
		}
		if msg.reload {
			m.busy = true
			return m, m.reload()
		}
		if c := m.flush(); c != nil {
			return m, c
		}
		if m.quitting {
			return m, tea.Quit
		}
	case tea.PasteMsg:
		m.paste(msg.Content)
	case tea.KeyPressMsg:
		return m.key(msg)
	case tea.MouseClickMsg:
		return m.click(msg)
	case tea.MouseWheelMsg:
		code := tea.KeyUp
		if msg.Button == tea.MouseWheelDown {
			code = tea.KeyDown
		} else if msg.Button != tea.MouseWheelUp {
			return m, nil
		}
		return m.key(tea.KeyPressMsg{Code: code})
	}
	return m, nil
}

func (m Model) quit(hard bool) (Model, tea.Cmd) {
	if m.quitting && hard {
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

func (m Model) key(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	s := msg.String()
	if s == "ctrl+c" {
		return m.quit(true)
	}
	m.bad = false
	if m.modal() {
		group := fmt.Sprint("fenster", m.seq)
		c := m.change(group, func() { m.modalKey(msg) })
		return m, c
	}
	if m.help {
		m.help = false
		if s != "q" {
			return m, nil
		}
	}
	switch s {
	case "q":
		return m.quit(false)
	case "?", "f1":
		m.help = true
		return m, nil
	case "tab":
		m.open((m.tab + 1) % len(tabs))
		return m, nil
	case "shift+tab":
		m.open((m.tab + len(tabs) - 1) % len(tabs))
		return m, nil
	case "1", "2", "3", "4", "5", "6":
		m.open(int(s[0] - '1'))
		return m, nil
	case "u", "ctrl+z":
		c := m.change("", m.undoLast)
		return m, c
	case "f5":
		if !m.busy && !m.dirtyKb && !m.dirtyMs {
			m.busy = true
			m.say(reading)
			return m, m.reload()
		}
		return m, nil
	}
	var c tea.Cmd
	group := fmt.Sprint(m.tab, "/", m.row, "/", m.kr, "/", m.kc, "/", s == "enter")
	w := m.change(group, func() { c = m.tabKey(s) })
	return m, tea.Batch(w, c)
}

func (m *Model) open(tab int) { m.tab, m.row = tab, 0 }

func (m *Model) tabKey(s string) tea.Cmd {
	switch m.tab {
	case tabLight:
		m.keyLight(s)
	case tabKeys:
		m.keyKeys(s)
	case tabMouse:
		m.keyMouse(s)
	case tabExtras:
		m.keyExtras(s)
	case tabPresets:
		m.keyPresets(s)
	case tabProfiles:
		return m.keyProfiles(s)
	}
	return nil
}

// click uebersetzt Mausklicks in dieselben Schritte wie die Tasten.
func (m Model) click(msg tea.MouseClickMsg) (Model, tea.Cmd) {
	id, at := m.zones.hit(msg.X, msg.Y)
	kind, arg, _ := strings.Cut(id, ":")
	n, _ := strconv.Atoi(arg)
	press := func(code rune, text string) (Model, tea.Cmd) { return m.key(tea.KeyPressMsg{Code: code, Text: text}) }
	if m.help {
		m.help = false
		return m, nil
	}
	if m.modal() {
		switch kind {
		case "item":
			m.list.at = n
			return press(tea.KeyEnter, "")
		case "slide":
			v := []float64{m.picker.h, m.picker.s, m.picker.v}[n]
			m.picker.row = n
			m.picker.slide(n, at*0.999-v)
		case "swatch":
			m.picker.row, m.picker.hex = 3, ""
			m.picker.set(palette[n])
		case "ok":
			return press(tea.KeyEnter, "")
		case "yes":
			return press('j', "j")
		case "cancel":
			return press(tea.KeyEscape, "")
		}
		return m, nil
	}
	switch kind {
	case "tab":
		m.open(n)
	case "help":
		m.help = true
	case "row":
		again := m.row == n
		m.row = n
		if again {
			return press(tea.KeyEnter, "")
		}
	case "less":
		m.row = n
		return press(tea.KeyLeft, "")
	case "more":
		m.row = n
		return press(tea.KeyRight, "")
	case "bar":
		m.row = n
		c := m.change("balken", func() {
			if m.tab == tabLight && n == 2 {
				m.kb.Light = m.kb.Light.WithBrightness(byte(at*100 + 0.5))
			} else if m.tab == tabLight {
				m.kb.Light = m.kb.Light.WithSpeed(byte(at*255 + 0.5))
			}
		})
		return m, c
	case "effect":
		m.row = 0
		c := m.change("effekt", func() { m.kb.Light = m.kb.Light.WithEffect(keyboard.Effects[n].ID) })
		return m, c
	case "part":
		m.parts ^= preset.Part(1 << n)
	case "key":
		if m.tab != tabKeys {
			m.open(tabKeys)
		}
		r, col := n/100, n%100
		again := r == m.kr && col == m.kc
		m.kr, m.kc = r, col
		if again || msg.Button == tea.MouseRight {
			return press(tea.KeySpace, "")
		}
	}
	return m, nil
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

func one(d int) int { return min(max(d, -1), 1) }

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

// next waehlt den naechsten Wert einer Liste, ohne umzubrechen.
func next(steps []int, v, d int) int {
	i := slices.Index(steps, v)
	if i < 0 { // unbekannter Wert: naechstgroesserer
		i = max(slices.IndexFunc(steps, func(s int) bool { return s > v }), 0)
		return steps[i]
	}
	return steps[min(max(i+one(d), 0), len(steps)-1)]
}

func effectNames() []string {
	var out []string
	for _, e := range keyboard.Effects {
		out = append(out, e.Name)
	}
	return out
}

func themeNames() []string {
	var out []string
	for _, t := range preset.Themes {
		out = append(out, t.Name)
	}
	return out
}

func (m *Model) setTheme(i int) {
	n := len(preset.Themes)
	m.theme = (i%n + n) % n
	m.kb.State = preset.Themes[m.theme].Apply(m.kb.State)
}

// Zeilen im Licht-Tab: Effekt, Farbe, Helligkeit, Tempo, Farbthema.
func (m *Model) keyLight(s string) {
	if m.kb == nil || m.move(s, 5) {
		return
	}
	l := m.kb.Light
	d := dir(s)
	if s == "enter" {
		switch m.row {
		case 0:
			m.choose("Effekt", effectNames(), keyboard.EffectByID(l.Effect()).Name, func(m *Model, v string) error {
				i := slices.Index(effectNames(), v)
				m.kb.Light = m.kb.Light.WithEffect(keyboard.Effects[i].ID)
				return nil
			})
		case 1:
			m.pick("Farbe", keyboard.RGB(l.Color()), true, func(m *Model, c keyboard.RGB) error {
				m.kb.Light = m.kb.Light.WithColor(c)
				if !keyboard.EffectByID(m.kb.Light.Effect()).Color {
					m.kb.Light = m.kb.Light.WithEffect(2)
				}
				return nil
			})
		case 4:
			cur := ""
			if m.theme >= 0 {
				cur = preset.Themes[m.theme].Name
			}
			m.choose("Farbthema", themeNames(), cur, func(m *Model, v string) error {
				m.setTheme(slices.Index(themeNames(), v))
				return nil
			})
		}
		return
	}
	if d == 0 {
		return
	}
	switch m.row {
	case 0:
		i := slices.IndexFunc(keyboard.Effects, func(e keyboard.Effect) bool { return e.ID == l.Effect() })
		n := len(keyboard.Effects)
		l = l.WithEffect(keyboard.Effects[((max(i, 0)+one(d))%n+n)%n].ID)
	case 1:
		h, sat, v := toHSV(l.Color())
		if sat < 0.05 { // Grau hat keinen Farbton
			sat, v = 1, 1
		}
		l = l.WithColor(hsv(frac(h+float64(clampStep(d, 1, 8))/72), sat, v))
	case 2:
		l = l.WithBrightness(stepByte(l.Brightness(), clampStep(d, 5, 20), 100))
	case 3:
		l = l.WithSpeed(stepByte(l.Speed(), clampStep(d, 5, 25), 255))
	case 4:
		if m.theme < 0 && d < 0 {
			m.setTheme(-1)
		} else {
			m.setTheme(m.theme + one(d))
		}
		return
	}
	m.kb.Light = l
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

func (m *Model) keyKeys(s string) {
	switch s {
	case "up":
		m.moveKey(-1, 0)
		return
	case "down":
		m.moveKey(1, 0)
		return
	case "left":
		m.moveKey(0, -1)
		return
	case "right":
		m.moveKey(0, 1)
		return
	case "space":
		p := maps.Clone(m.picked)
		id := m.cursor().Slot()
		p[id] = !p[id]
		m.picked = p
		return
	case "w": // die typischen Spieltasten
		p := map[int]bool{}
		for _, row := range keyboard.Layout {
			for _, k := range row {
				if strings.Contains("WASD", k.Label) {
					p[k.Slot()] = true
				}
			}
		}
		m.picked = p
		return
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
		return
	case "e":
		m.layer = 1 - m.layer
		return
	}
	if m.kb == nil {
		return
	}
	keys := m.targets()
	cur := m.cursor().Slot()
	lim := m.kb.limits
	if slices.Contains([]string{"+", "-", "t", "r", "R", "shift+r"}, s) {
		free := slices.DeleteFunc(slices.Clone(keys), func(k keyboard.Key) bool {
			_, locked := m.kb.Pairs.Find(k.Slot())
			return locked
		})
		if len(free) == 0 {
			m.fail(errors.New("gesperrt: Diese Taste gehört zu einem Tastenpaar (SOCD), siehe Extras"))
			return
		}
		keys = free
		if _, locked := m.kb.Pairs.Find(cur); locked {
			cur = keys[0].Slot()
		}
	}
	switch s {
	case "f":
		m.pick(fmt.Sprintf("Farbe für %d Taste(n)", len(keys)), m.kb.Colors[cur], false, func(m *Model, c keyboard.RGB) error {
			for _, k := range keys {
				for _, i := range k.LEDs() {
					m.kb.Colors[i] = c
				}
			}
			m.kb.Light = m.kb.Light.WithEffect(keyboard.EffectCustom)
			m.theme = -1
			return nil
		})
	case "+", "-":
		d := int(max(lim.TravelStep, 50))
		if s == "-" {
			d = -d
		}
		for _, k := range keys {
			i := k.Slot()
			m.kb.Travel[i] = uint16(min(max(int(m.kb.Travel[i])+d, int(lim.TravelMin)), int(lim.TravelMax)))
		}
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
				m.kb.Travel[k.Slot()] = n
			}
			return nil
		})
	case "r":
		on := !m.kb.Rapid[cur].On
		for _, k := range keys {
			m.kb.Rapid[k.Slot()].On = on
		}
	case "R", "shift+r":
		m.ask("Rapid Trigger Drücken/Loslassen in mm, z. B. 0.3/0.3", "", func(m *Model, v string) error {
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
				m.kb.Rapid[k.Slot()] = keyboard.Rapid{On: true, Press: press, Release: release}
			}
			return nil
		})
	case "b", "enter":
		layer := m.layer
		title := "Neue Belegung für " + m.cursor().Label
		if layer == 1 {
			title += " (mit Fn)"
		}
		m.choose(title, keyboard.ActionNames(), m.kb.Keymap[layer][cur].String(), func(m *Model, v string) error {
			a, err := keyboard.ParseAction(v)
			if err == nil {
				m.kb.Keymap[layer][cur] = a
			}
			return err
		})
	}
}

func mm(v uint16) float64 { return float64(v) / 1000 }

// Zeilen im Maus-Tab: 0 bis 7 Werte, ab stageRow DPI, danach Tasten 2 bis 6.
const (
	stageCountRow = 7
	stageRow      = 8
)

func functionNames() []string {
	var out []string
	for _, f := range mouse.Functions {
		out = append(out, f.Name)
	}
	return out
}

func (m *Model) keyMouse(s string) {
	if m.ms == nil {
		return
	}
	st := m.ms.set
	keyRow := stageRow + st.Stages()
	if m.move(s, keyRow+mouse.Buttons-1) {
		return
	}
	d := dir(s)
	toggle := d != 0 || s == "enter" || s == "space"
	var err error
	switch r := m.row; {
	case r >= keyRow:
		b := r - keyRow + 1
		names := functionNames()
		if s == "enter" {
			m.choose("Maustaste "+mouse.ButtonNames[b], names, st.Button(b), func(m *Model, v string) error {
				n, err := m.ms.set.WithButton(b, v)
				if err == nil {
					m.ms.set = n
				}
				return err
			})
			return
		}
		if d == 0 {
			return
		}
		n := len(names)
		st, err = st.WithButton(b, names[((max(slices.Index(names, st.Button(b)), 0)+one(d))%n+n)%n])
	case r >= stageRow && s == "space":
		st, err = st.WithActive(r - stageRow)
	case r >= stageRow && s == "enter":
		i := r - stageRow
		m.ask(fmt.Sprintf("DPI für Stufe %d", i+1), "", func(m *Model, v string) error {
			n, err := strconv.Atoi(strings.TrimSpace(v))
			if err != nil {
				return fmt.Errorf("%q ist keine Zahl", v)
			}
			st, err := m.ms.set.WithDPI(i, n)
			if err == nil {
				m.ms.set = st
			}
			return err
		})
		return
	case r == 3 && toggle:
		st = st.WithMotionSync(!st.MotionSync())
	case r == 4 && toggle:
		st = st.WithRipple(!st.Ripple())
	case r == 5 && toggle:
		st = st.WithLineFix(!st.LineFix())
	case d == 0:
		return
	case r == 0:
		st, err = st.WithRate(next(mouse.Rates, st.Rate(), d))
	case r == 1:
		st, err = st.WithLiftOff(min(max(st.LiftOff()+float64(one(d))/10, 0.7), 1.7))
	case r == 2:
		st, err = st.WithDebounce(next(mouse.DebounceSteps, st.Debounce(), d))
	case r == 6:
		st, err = st.WithSleep(next(mouse.SleepSteps, st.Sleep(), d))
	case r == stageCountRow:
		st, err = st.WithStages(min(max(st.Stages()+one(d), 1), mouse.MaxStages))
	default:
		x, _ := st.StageDPI(r - stageRow)
		st, err = st.WithDPI(r-stageRow, min(max(x+clampStep(d, 50, 500), mouse.MinDPI), mouse.MaxDPI))
	}
	if err != nil {
		m.fail(err)
		return
	}
	m.ms.set = st
}

// Plaetze der Tasten A und D.
const keyA, keyD = 2*keyboard.Cols + 1, 2*keyboard.Cols + 3

var socdModes = []struct {
	mode keyboard.SOCD
	name string
}{
	{keyboard.SOCDOff, "aus"}, {keyboard.SOCDLast, "letzte Taste gewinnt"},
	{keyboard.SOCDFirst, "A hat Vorrang"}, {keyboard.SOCDSecond, "D hat Vorrang"},
	{keyboard.SOCDNeutral, "beide heben sich auf"},
}

func socdNames() []string {
	var out []string
	for _, m := range socdModes {
		out = append(out, m.name)
	}
	return out
}

func (m Model) socdIndex() int {
	cur := m.kb.SOCD(keyA, keyD)
	for i, x := range socdModes {
		if x.mode == cur {
			return i
		}
	}
	return 0
}

func (m *Model) setSOCD(i int) error {
	s, err := m.kb.WithSOCD(keyA, keyD, socdModes[i].mode)
	if err == nil {
		m.kb.State = s
	}
	return err
}

// Zeilen im Extras-Tab: Win-Sperre, Totzone oben, Totzone unten, Abtastrate,
// SOCD.
func (m *Model) keyExtras(s string) {
	if m.kb == nil || m.move(s, 5) {
		return
	}
	d := dir(s)
	e := &m.kb.Extra
	dead := func(v *uint16) {
		*v = uint16(min(max(int(*v)+clampStep(d, 10, 50), 0), keyboard.MaxDeadZone))
	}
	switch {
	case m.row == 0 && (d != 0 || s == "enter" || s == "space"):
		*e = e.WithWinLock(!e.WinLock())
	case m.row == 1 && d != 0:
		dead(&e.DeadTop)
	case m.row == 2 && d != 0:
		dead(&e.DeadBottom)
	case m.row == 4 && d != 0:
		if err := m.setSOCD(min(max(m.socdIndex()+one(d), 0), len(socdModes)-1)); err != nil {
			m.fail(err)
		}
	case m.row == 4 && (s == "enter" || s == "space"):
		m.choose("SOCD: A und D zugleich gedrückt", socdNames(), socdModes[m.socdIndex()].name, func(m *Model, v string) error {
			return m.setSOCD(slices.Index(socdNames(), v))
		})
	case m.row == 3 && (d != 0 || s == "enter"):
		// Bewusst nur ueber die Auswahl: die Tastatur startet dabei neu.
		var names []string
		for _, r := range keyboard.Rates {
			names = append(names, fmt.Sprintf("%d Hz", r))
		}
		m.choose("Abtastrate (Tastatur startet kurz neu)", names, fmt.Sprintf("%d Hz", e.Rate), func(m *Model, v string) error {
			m.kb.Extra.Rate = keyboard.Rates[slices.Index(names, v)]
			return nil
		})
	}
}

func (m *Model) keyPresets(s string) {
	if m.move(s, len(preset.All)) {
		return
	}
	switch s {
	case "l", "t", "m", "d", "w":
		m.parts ^= preset.Part(1 << strings.Index("ltmdw", s))
	case "enter":
		p := preset.All[m.row]
		var missing []string
		var err error
		if m.kb != nil {
			m.kb.State = p.Keyboard(m.kb.State, m.kb.limits, m.parts)
			m.theme = -1
		} else if m.parts&(preset.Light|preset.Keys|preset.WinLock) != 0 {
			missing = append(missing, "Tastatur")
		}
		if m.ms != nil {
			var n mouse.Settings
			if n, err = p.Mouse(m.ms.set, m.parts); err == nil {
				m.ms.set = n
			}
		} else if m.parts&(preset.Mouse|preset.DPI) != 0 {
			missing = append(missing, "Maus")
		}
		switch {
		case err != nil:
			m.fail(err)
		case len(missing) > 0:
			m.fail(fmt.Errorf("nicht erreichbar, dort nichts geändert: %s", strings.Join(missing, ", ")))
		default:
			m.say("Preset „" + p.Name + "“ ist bereits aktiv.")
		}
	}
}

func (m *Model) keyProfiles(s string) tea.Cmd {
	if m.move(s, len(m.profiles)) {
		return nil
	}
	if m.busy || m.dirtyKb || m.dirtyMs {
		if s == "s" || s == "n" || s == "x" || s == "enter" {
			m.say("Moment, die Geräte sind noch beschäftigt …")
		}
		return nil
	}
	if s == "s" {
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
		return nil
	}
	if m.row >= len(m.profiles) {
		return nil
	}
	name := m.profiles[m.row]
	switch s {
	case "n":
		m.ask("Neuer Name für "+name, name, func(m *Model, v string) error {
			if err := profile.Rename(name, strings.TrimSpace(v)); err != nil {
				return err
			}
			m.profiles = profile.List()
			m.say("Umbenannt.")
			return nil
		})
	case "x", "delete":
		m.confirm = &confirm{"Profil „" + name + "“ endgültig löschen?", func(m *Model) error {
			if err := profile.Delete(name); err != nil {
				return err
			}
			m.profiles = profile.List()
			m.row = min(m.row, max(len(m.profiles)-1, 0))
			m.say("Profil gelöscht.")
			return nil
		}}
	case "enter":
		m.undo = append(m.undo, m.snap())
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
			return doneMsg{err: err, note: "Profil " + name + " geladen.  u nimmt es zurück", reload: true}
		}
	}
	return nil
}
