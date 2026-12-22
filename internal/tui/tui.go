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

	"gear/internal/aura"
	"gear/internal/device"
	"gear/internal/drives"
	"gear/internal/keyboard"
	"gear/internal/mchose"
	"gear/internal/mouse"
	"gear/internal/pods"
	"gear/internal/preset"
	"gear/internal/profile"
	"gear/internal/scene"
)

const (
	tabLight = iota
	tabTrigger
	tabMap
	tabMouse
	tabExtras
	tabPresets
	tabProfiles
	tabBoard  // letzter in der Leiste: faellt ohne Controller weg
	tabDrives // ab hier nur ueber die Startseite
	tabPods
	tabScenes
	tabOverview
	tabMchose
)

var tabs = []string{"LICHT", "AUSLÖSUNG", "BELEGUNG", "MAUS", "EXTRAS", "PRESETS", "PROFILE", "BOARD"}

const (
	frameTime = 90 * time.Millisecond
	maxUndo   = 100
)

type kbState struct {
	keyboard.State
	version string
	limits  keyboard.Limits
	ace     bool // zeigt die Ace 68 GT, Änderungen gehen an mc.Board
}

type msState struct {
	info mouse.Info
	set  mouse.Settings
}

type loadedMsg struct {
	board      *aura.Light
	berr       error
	kb         *kbState
	ms         *msState
	kerr, merr error
	mc         mchoseMsg
	atk        string // Pfade beim Lesen
}
type atkMsg struct{}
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
	bd *aura.Light
	mc *mchose.State
}

// snapshot ist der Stand vor einer Aenderung.
type snapshot struct {
	kb    *keyboard.State
	ms    *mouse.Settings
	bd    *aura.Light
	mc    mchose.State
	group string
	at    time.Time
}

// Model: Handler aendern nur kb und ms. change bemerkt den Unterschied,
// merkt sich den alten Stand und schreibt gebuendelt.
type Model struct {
	w, h       int
	home       bool // Startseite
	at         int  // Auswahl darauf
	tab, row   int
	kr, kc     int  // Cursor auf der Tastatur
	onRows     bool // Regler statt Tastatur haben den Fokus
	dragging   bool
	layer      int // 0 Hauptebene, 1 Fn
	picked     map[int]bool
	parts      preset.Part
	theme      int
	kb         *kbState
	ms         *msState
	board      *aura.Light // nil: kein Controller
	kerr, merr error
	drives     []drives.Drive
	derr       error
	pods       []pods.Device
	poderr     error
	link       link
	scenes     scene.File
	scerr      error
	sys        systemMsg
	mc         mchose.State
	mcSynced   mchose.State
	mcPaths    string
	mcTried    time.Time
	atkPaths   string
	mcerr      error
	mcWASD     bool // MCHOSE: Ausloesung nur fuer WASD
	profiles   []string

	synced           *keyboard.State // zuletzt am Geraet bestaetigt
	dirtyKb, dirtyMs bool
	dirtyBd, dirtyMc bool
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
	scenes, scerr := scene.Load()
	return Model{scenes: scenes, scerr: scerr, home: true, w: 80, h: 24, picked: map[int]bool{}, parts: preset.Default, theme: -1, load: load, onRows: true,
		zones: &zones{}, profiles: profile.List(), busy: true, status: reading}
}

func Run() error {
	_, err := tea.NewProgram(New()).Run()
	return err
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(m.reload(), listDrives, listPods, readSystem, watchDrives())
}

func (m Model) reload() tea.Cmd { return func() tea.Msg { return m.load() } }

func load() tea.Msg {
	r := loadedMsg{atk: atkPaths()}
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
	if aura.Present() {
		l, err := profile.ReadBoard()
		r.board, r.berr = &l, err
	}
	ms := loadMouse()
	r.ms, r.merr = ms.ms, ms.err
	r.mc = loadMchose()
	return r
}

func atkPaths() string {
	return strings.Join(append(keyboard.Paths(), mouse.Paths()...), " ")
}

// idle: nichts laeuft, nichts wartet aufs Schreiben, kein Fenster ist offen.
func (m Model) idle() bool {
	return !m.busy && !m.modal() && !m.dirtyKb && !m.dirtyMs && !m.dirtyBd && !m.dirtyMc
}

// watchAtk meldet, wenn eine ATK-Tastatur oder ein Dongle an- oder abgesteckt wurde.
func (m Model) watchAtk() tea.Cmd {
	if !m.idle() {
		return nil
	}
	old := m.atkPaths
	return func() tea.Msg {
		if atkPaths() == old {
			return nil
		}
		time.Sleep(500 * time.Millisecond) // udev gibt den Zugriff kurz danach frei
		return atkMsg{}
	}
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
	if m.rs6() {
		k := m.kb.State
		s.kb = &k
	}
	if m.ms != nil {
		x := m.ms.set
		s.ms = &x
	}
	if m.board != nil {
		x := *m.board
		s.bd = &x
	}
	s.mc = m.mc
	return s
}

// change fuehrt fn aus und plant das Schreiben, wenn sich Werte geaendert
// haben. Schnelle Schritte derselben Gruppe sind ein Rueckgaengig-Schritt.
func (m *Model) change(group string, fn func()) tea.Cmd {
	old := m.snap()
	var shown keyboard.State
	if m.kb != nil {
		shown = m.kb.State
	}
	fn()
	if m.kb != nil && m.kb.ace {
		if m.mc == old.mc && m.kb.State != shown {
			b, err := m.mc.Board.WithState(m.kb.State)
			if err != nil {
				m.fail(err)
			}
			m.mc.Board = b
		}
		m.showAce()
	}
	kb := old.kb != nil && m.kb != nil && *old.kb != m.kb.State
	ms := old.ms != nil && m.ms != nil && *old.ms != m.ms.set
	bd := old.bd != nil && m.board != nil && *old.bd != *m.board
	mc := old.mc != m.mc
	if !kb && !ms && !bd && !mc {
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
	m.dirtyBd, m.dirtyMc = m.dirtyBd || bd, m.dirtyMc || mc
	m.seq++
	n := m.seq
	if !m.bad {
		m.say("Ändere …")
	}
	delay := 600 * time.Millisecond
	if bd || mc && (old.mc.Board.Set != m.mc.Board.Set || old.mc.Board.SOCD() != m.mc.Board.SOCD()) || kb && !ms && (old.kb.Light != m.kb.Light || old.kb.Pairs != m.kb.Pairs) {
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
	if s.kb != nil && m.rs6() {
		m.kb.State = *s.kb
	}
	if s.ms != nil && m.ms != nil {
		m.ms.set = *s.ms
	}
	if s.bd != nil && m.board != nil {
		*m.board = *s.bd
	}
	m.mc = s.mc
	m.theme = -1
}

func (m *Model) flush() tea.Cmd {
	if m.busy || !m.dirtyKb && !m.dirtyMs && !m.dirtyBd && !m.dirtyMc {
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
	if m.dirtyBd && m.board != nil {
		l := *m.board
		d.bd = &l
	}
	mcBase := m.mcSynced
	if m.dirtyMc {
		s := m.mc
		d.mc = &s
	}
	m.dirtyKb, m.dirtyMs, m.dirtyBd, m.dirtyMc, m.busy = false, false, false, false, true
	return func() tea.Msg {
		var e1, e2, e3, e4 error
		if d.kb != nil {
			*d.kb, e1 = device.ApplyKeyboard(*d.kb, base)
		}
		if d.ms != nil {
			e2 = device.ApplyMouse(*d.ms)
		}
		if d.bd != nil {
			e3 = device.ApplyBoard(*d.bd)
		}
		if d.mc != nil {
			e4 = mchose.Apply(*d.mc, mcBase)
		}
		d.err = errors.Join(e1, e2, e3, e4)
		return d
	}
}

func (m Model) animating() bool {
	return !m.home && m.tab == tabLight && m.kb != nil && !m.help && !m.blurred && m.picker == nil && moving(m.kb.Light.Effect())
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
		m.board, m.atkPaths = msg.board, msg.atk
		m.synced, m.dirtyKb, m.dirtyMs, m.dirtyBd, m.dirtyMc = nil, false, false, false, false
		m.gotMchose(msg.mc)
		if m.board == nil && m.tab == tabBoard {
			m.open(tabLight)
		}
		if msg.berr != nil {
			m.fail(msg.berr)
		}
		if m.rs6() {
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
	case atkMsg:
		if m.idle() {
			m.busy = true
			m.say(reading)
			return m, m.reload()
		}
	case drivesTick:
		// Die Geraete stehen in jedem Bereich oben rechts.
		watch := tea.Batch(m.watchMchose(), m.watchAtk(), watchDrives())
		if m.home || m.tab == tabDrives {
			return m, tea.Batch(listDrives, listPods, watch)
		}
		switch m.tab {
		case tabPods, tabScenes:
			return m, tea.Batch(listPods, watch)
		case tabOverview:
			return m, tea.Batch(listDrives, listPods, readSystem, watch)
		}
		return m, watch
	case mchoseMsg:
		if !m.busy && !m.dirtyMc {
			m.gotMchose(msg)
		}
	case systemMsg:
		m.sys = msg
	case podsMsg:
		return m, m.gotPods(msg)
	case dialMsg:
		return m, m.dialed(msg)
	case podStateMsg:
		return m, m.podState(msg)
	case drivesMsg:
		m.drives, m.derr = msg.list, msg.err
		if m.tab == tabDrives {
			m.row = min(m.row, max(len(m.slots())-1, 0))
		}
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
			return m, tea.Batch(m.reload(), listDrives)
		}
		if msg.mc != nil {
			m.mcSynced = *msg.mc
		}
		if msg.kb != nil {
			m.synced = msg.kb
			if m.rs6() && m.kb.Pairs == msg.kb.Pairs {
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
		switch m.tab {
		case tabDrives:
			return m, listDrives
		case tabPods:
			return m, listPods
		}
	case tea.PasteMsg:
		m.paste(msg.Content)
	case tea.KeyPressMsg:
		return m.key(msg)
	case tea.MouseClickMsg:
		return m.click(msg)
	case tea.MouseReleaseMsg:
		m.dragging = false
	case tea.MouseMotionMsg:
		// Ziehen markiert weitere Tasten.
		if id, _ := m.zones.hit(msg.X, msg.Y); m.dragging && strings.HasPrefix(id, "key:") && !m.modal() {
			n, _ := strconv.Atoi(id[4:])
			if m.kr != n/100 || m.kc != n%100 {
				m.kr, m.kc = n/100, n%100
				m.mark(m.cursor().Slot(), true)
			}
		}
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
	}
	if m.home && s != "s" && s != "f5" {
		return m.keyHome(s), nil
	}
	switch s {
	case "esc":
		if len(m.picked) == 0 { // sonst leert es erst die Auswahl
			m.home = true
			return m, nil
		}
	case "tab", "shift+tab":
		if m.tab >= tabDrives { // steht nicht in der Leiste
			m.home = true
			return m, nil
		}
		if s == "shift+tab" {
			m.open((m.tab + len(m.tabs()) - 1) % len(m.tabs()))
			return m, nil
		}
		m.open((m.tab + 1) % len(m.tabs()))
		return m, nil
	case "1", "2", "3", "4", "5", "6", "7", "8":
		if n := int(s[0] - '1'); n < len(m.tabs()) {
			m.open(n)
		}
		return m, nil
	case "s":
		c := m.change(fmt.Sprint("socd", m.seq), m.toggleSOCD)
		return m, c
	case "u", "ctrl+z":
		c := m.change("", m.undoLast)
		return m, c
	case "f5":
		if !m.busy && !m.dirtyKb && !m.dirtyMs && !m.dirtyBd && !m.dirtyMc {
			m.busy = true
			m.say(reading)
			return m, m.reload()
		}
		return m, nil
	}
	var c tea.Cmd
	group := fmt.Sprint(m.tab, "/", m.row, "/", m.onRows, "/", m.kr, "/", m.kc, "/", s == "enter")
	w := m.change(group, func() { c = m.tabKey(s) })
	return m, tea.Batch(w, c)
}

func (m Model) tabs() []string {
	if m.board == nil {
		return tabs[:tabBoard]
	}
	return tabs
}

func (m *Model) open(tab int) {
	m.home = false
	m.tab, m.row = tab, 0
	m.onRows = tab != tabTrigger && tab != tabMap
}

func (m *Model) toggleSOCD() {
	if m.kb == nil && !m.mc.HasBoard {
		m.fail(errors.New("Tastatur nicht erreichbar"))
		return
	}
	on := !m.socdOn() // ist es irgendwo an, geht es ueberall aus
	if m.rs6() && on != (m.kb.SOCD(keyA, keyD) != keyboard.SOCDOff) {
		s, err := profile.ToggleSOCD(m.kb.State)
		if err != nil {
			m.fail(err)
			return
		}
		m.kb.State = s
	}
	if m.mc.HasBoard {
		b, err := m.mc.Board.WithSOCD(on)
		if err != nil {
			m.fail(fmt.Errorf("Ace 68 GT: %w", err))
			return
		}
		m.mc.Board = b
	}
}

// rs6: die Tastatur-Bereiche zeigen die RS6 Plus.
func (m Model) rs6() bool { return m.kb != nil && !m.kb.ace }

// showAce stellt die Tastatur-Bereiche auf die Ace, solange keine RS6 Plus da ist.
func (m *Model) showAce() {
	if m.rs6() {
		return
	}
	m.kb = nil
	if m.mc.HasBoard {
		m.kb = &kbState{State: m.mc.Board.State(), limits: mchose.Limits, ace: true}
	}
}

func (m Model) effects() []keyboard.Effect {
	if m.kb != nil && m.kb.ace {
		return mchose.StateEffects
	}
	return keyboard.Effects
}

func (m Model) effect() keyboard.Effect {
	id := m.kb.Light.Effect()
	for _, e := range m.effects() {
		if e.ID == id {
			return e
		}
	}
	return keyboard.EffectByID(id)
}

func (m Model) socdOn() bool {
	return m.rs6() && m.kb.SOCD(keyA, keyD) != keyboard.SOCDOff || m.mc.HasBoard && m.mc.Board.SOCD()
}

func (m *Model) tabKey(s string) tea.Cmd {
	switch m.tab {
	case tabLight:
		if !m.keyBoard(s) {
			m.keyLight(s)
		}
	case tabTrigger:
		m.keyTrigger(s)
	case tabMap:
		m.keyMap(s)
	case tabMouse:
		m.keyMouse(s)
	case tabExtras:
		m.keyExtras(s)
	case tabPresets:
		m.keyPresets(s)
	case tabProfiles:
		return m.keyProfiles(s)
	case tabBoard:
		return m.keyPC(s)
	case tabDrives:
		return m.keyDrives(s)
	case tabPods:
		return m.keyPods(s)
	case tabScenes:
		return m.keyScenes(s)
	case tabOverview:
		return m.keyOverview(s)
	case tabMchose:
		m.keyMchose(s)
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
		case "cat":
			m.list.cat, m.list.at = n, 0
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
	case "home":
		m.at = n
		m.open(m.entries()[n].tab)
	case "start":
		m.home = true
	case "tab":
		m.open(n)
	case "help":
		m.help = true
	case "row":
		again := m.row == n && m.onRows
		m.row, m.onRows = n, true
		if again {
			return press(tea.KeyEnter, "")
		}
	case "mount":
		m.row = n
		return press(tea.KeyEnter, "")
	case "eject":
		m.row = n
		return press('a', "a")
	case "less":
		m.row, m.onRows = n, true
		return press(tea.KeyLeft, "")
	case "more":
		m.row, m.onRows = n, true
		return press(tea.KeyRight, "")
	case "socd":
		return press('s', "s")
	case "group":
		m.pickGroup(n)
	case "bar":
		m.row, m.onRows = n, true
		c := m.change("balken", func() {
			if m.tab == tabBoard {
				m.board.Brightness = byte(at*100 + 0.5)
			} else if m.tab == tabMchose {
				m.mc.Board = m.mc.Board.WithBrightness(int(at*100 + 0.5))
			} else if m.tab == tabLight && n == 2 {
				m.kb.Light = m.kb.Light.WithBrightness(byte(at*100 + 0.5))
			} else if m.tab == tabLight {
				m.kb.Light = m.kb.Light.WithSpeed(byte(at*255 + 0.5))
			}
		})
		return m, c
	case "effect":
		m.row, m.onRows = 0, true
		c := m.change("effekt", func() { m.kb.Light = m.kb.Light.WithEffect(m.effects()[n].ID) })
		return m, c
	case "part":
		m.parts ^= preset.Part(1 << n)
	case "key":
		if m.tab == tabPresets {
			return m, nil
		}
		m.kr, m.kc = n/100, n%100
		if m.tab == tabMap {
			m.picked = map[int]bool{}
			m.onRows = false
			return m, nil
		}
		m.toggleMark()
		m.dragging = true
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

func (m Model) effectNames() []string {
	var out []string
	for _, e := range m.effects() {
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

// Zeilen im Licht-Tab: Effekt, Farbe, Helligkeit, Tempo, Farbthema, Auswahl.
func (m *Model) keyLight(s string) {
	if m.kb == nil || m.moveRows(s, 6) {
		return
	}
	if s == "f" || m.row == 5 && s == "enter" {
		m.paintKeys()
		return
	}
	l := m.kb.Light
	d := dir(s)
	if s == "enter" {
		switch m.row {
		case 0:
			m.choose("Effekt", m.effectNames(), m.effect().Name, func(m *Model, v string) error {
				i := slices.Index(m.effectNames(), v)
				m.kb.Light = m.kb.Light.WithEffect(m.effects()[i].ID)
				return nil
			})
		case 1:
			m.pick("Farbe", keyboard.RGB(l.Color()), true, func(m *Model, c keyboard.RGB) error {
				m.kb.Light = m.kb.Light.WithColor(c)
				if !m.effect().Color {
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
		all := m.effects()
		i := slices.IndexFunc(all, func(e keyboard.Effect) bool { return e.ID == l.Effect() })
		n := len(all)
		l = l.WithEffect(all[((max(i, 0)+one(d))%n+n)%n].ID)
	case 1:
		h, sat, v := toHSV(l.Color())
		if sat < 0.05 { // Grau hat keinen Farbton
			sat, v = 1, 1
		}
		l = l.WithColor(hsv(frac(h+float64(clampStep(d, 1, 8))/72), sat, v))
	case 2:
		l = l.WithBrightness(stepByte(l.Brightness(), clampStep(d, 5, 20), 100))
	case 3:
		small, big := 5, 25
		if m.kb.ace { // kennt nur fünf Stufen
			small, big = 64, 64
		}
		l = l.WithSpeed(stepByte(l.Speed(), clampStep(d, small, big), 255))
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

const keyA, keyD = keyboard.KeyA, keyboard.KeyD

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
		_ = profile.RememberSOCD(socdModes[i].mode)
		m.kb.State = s
	}
	return err
}

// Zeilen im Extras-Tab: SOCD, Win-Sperre, Totzone oben, Totzone unten,
// Abtastrate.
func (m *Model) keyExtras(s string) {
	if m.kb != nil && m.kb.ace {
		m.keyAceExtras(s)
		return
	}
	if m.kb == nil || m.move(s, 5) {
		return
	}
	d := dir(s)
	e := &m.kb.Extra
	dead := func(v *uint16) {
		*v = uint16(min(max(int(*v)+clampStep(d, 10, 50), 0), keyboard.MaxDeadZone))
	}
	switch {
	case m.row == 1 && (d != 0 || s == "enter" || s == "space"):
		*e = e.WithWinLock(!e.WinLock())
	case m.row == 2 && d != 0:
		dead(&e.DeadTop)
	case m.row == 3 && d != 0:
		dead(&e.DeadBottom)
	case m.row == 0 && d != 0:
		if err := m.setSOCD(min(max(m.socdIndex()+one(d), 0), len(socdModes)-1)); err != nil {
			m.fail(err)
		}
	case m.row == 0 && (s == "enter" || s == "space"):
		m.choose("SOCD: A und D zugleich gedrückt", socdNames(), socdModes[m.socdIndex()].name, func(m *Model, v string) error {
			return m.setSOCD(slices.Index(socdNames(), v))
		})
	case m.row == 4 && (d != 0 || s == "enter"):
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

// Zeilen an der Ace: SOCD, Win-Sperre, Abtastrate.
func (m *Model) keyAceExtras(s string) {
	if m.move(s, 3) {
		return
	}
	d := dir(s)
	if d == 0 && s != "enter" && s != "space" {
		return
	}
	switch m.row {
	case 0:
		m.toggleSOCD()
	case 1:
		m.kb.Extra = m.kb.Extra.WithWinLock(!m.kb.Extra.WinLock())
	case 2:
		if d != 0 {
			m.kb.Extra.Rate = next(mchose.BoardRates, m.kb.Extra.Rate, d)
		}
	}
}

func (m *Model) keyPresets(s string) {
	if m.move(s, len(preset.All)) {
		return
	}
	switch s {
	case "l", "t", "m", "d", "w", "o":
		m.parts ^= preset.Part(1 << strings.Index("ltmdwo", s))
	case "enter":
		p := preset.All[m.row]
		var missing []string
		var err error
		if m.rs6() {
			m.kb.State = p.Keyboard(m.kb.State, m.kb.limits, m.parts)
			m.theme = -1
		}
		if m.mc.HasBoard {
			var b mchose.Board
			if b, err = p.Ace(m.mc.Board, m.parts); err == nil {
				m.mc.Board = b
			}
		} else if m.parts&(preset.Light|preset.Keys|preset.WinLock) != 0 {
			if m.mcerr != nil && strings.Contains(m.mcerr.Error(), "Ace 68 GT") {
				missing = append(missing, "Ace 68 GT")
			} else if m.kb == nil {
				missing = append(missing, "Tastatur")
			}
		}
		if m.ms != nil {
			var n mouse.Settings
			var e error
			if n, e = p.Mouse(m.ms.set, m.parts); e == nil {
				m.ms.set = n
			}
			err = errors.Join(err, e)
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
	if m.move(s, len(m.profiles)+1) {
		return nil
	}
	if m.busy || m.dirtyKb || m.dirtyMs {
		if s == "+" || s == "n" || s == "x" || s == "enter" {
			m.say("Moment, die Geräte sind noch beschäftigt …")
		}
		return nil
	}
	if s == "+" || m.row == 0 && s == "enter" {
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
	if m.row == 0 || m.row > len(m.profiles) {
		return nil
	}
	name := m.profiles[m.row-1]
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
			m.row = min(m.row, len(m.profiles))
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
