package tui

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"gear/internal/keyboard"
	"gear/internal/mchose"
)

// Bereich MCHOSE: Ace 68 GT und die Maeuse. Nur da, wenn etwas angesteckt ist.

type mchoseMsg struct {
	paths string
	state mchose.State
	err   error
}

// watchMchose liest neu, wenn sich die angesteckten Geraete geaendert haben.
func (m Model) watchMchose() tea.Cmd {
	if m.busy || m.dirtyMc || m.modal() {
		return nil
	}
	old := m.mcPaths
	// Funkmaus war aus: ab und zu nachsehen, ob sie inzwischen wach ist
	again := errors.Is(m.mcerr, mchose.ErrAsleep) && time.Since(m.mcTried) > 10*time.Second
	return func() tea.Msg {
		if p := mchose.Paths(); p == old {
			if !again {
				return nil
			}
		} else if p != "" {
			time.Sleep(500 * time.Millisecond) // udev gibt den Zugriff kurz danach frei
		}
		return loadMchose()
	}
}

func loadMchose() mchoseMsg {
	p := mchose.Paths()
	s, err := mchose.Read()
	return mchoseMsg{p, s, err}
}

func (m *Model) gotMchose(msg mchoseMsg) {
	same := m.mcPaths == msg.paths && sameSlots(m.mc, msg.state)
	m.mcPaths, m.mcerr, m.mcTried = msg.paths, msg.err, time.Now()
	m.mc, m.mcSynced = msg.state, msg.state
	m.showAce()
	if !same { // alte Staende gehoeren zu anderen Geraeten oder Speicherplaetzen
		m.undo = slices.Clone(m.undo)
		for i := range m.undo {
			m.undo[i].mc = msg.state
		}
	}
	if m.tab == tabMchose {
		m.row = min(m.row, max(len(m.mcRows())-1, 0))
	}
}

// sameSlots: gleiche Geraete auf denselben Speicherplaetzen.
func sameSlots(a, b mchose.State) bool {
	if a.HasBoard != b.HasBoard || a.Board.Profile != b.Board.Profile || a.N != b.N {
		return false
	}
	for i := range a.N {
		if a.Mice[i].Path != b.Mice[i].Path || a.Mice[i].Set[0] != b.Mice[i].Set[0] {
			return false
		}
	}
	return true
}

type mcRow struct {
	kind string
	mice int // Nummer der Maus
}

var aceRows = []string{"effekt", "farbe", "helligkeit", "tempo", "auswahl", "punkt", "rapid", "weg", "rate", "win"}

func (m Model) mcRows() []mcRow {
	var out []mcRow
	if m.mc.HasBoard {
		for _, k := range aceRows {
			out = append(out, mcRow{k, 0})
		}
	}
	for i := range m.mc.N {
		out = append(out, mcRow{"stufe", i}, mcRow{"dpi", i}, mcRow{"mrate", i})
	}
	return out
}

func (m Model) mcKeys() []int {
	if m.mcWASD {
		return mchose.WASD
	}
	return mchose.Keys
}

// usual ist der haeufigste Wert der Tasten, einzelne duerfen abweichen.
func usual[T comparable](at []int, f func(int) T) T {
	n := map[T]int{}
	best := f(at[0])
	for _, k := range at {
		v := f(k)
		if n[v]++; n[v] > n[best] {
			best = v
		}
	}
	return best
}

func aceEffects() []string {
	var out []string
	for _, e := range mchose.Effects {
		out = append(out, e.Name)
	}
	return out
}

func aceHasColor(id byte) bool {
	for _, e := range mchose.Effects {
		if e.ID == id {
			return e.Color
		}
	}
	return true
}

func hundredths(v string) (int, error) {
	x, err := parseMM(v)
	return int(x+5) / 10, err
}

func (m *Model) keyMchose(s string) {
	rows := m.mcRows()
	if m.move(s, len(rows)) || len(rows) == 0 {
		return
	}
	d := dir(s)
	enter := s == "enter"
	if d == 0 && !enter {
		return
	}
	r := rows[m.row]
	b := &m.mc.Board
	ms := &m.mc.Mice[r.mice]
	at := m.mcKeys()
	keep := func(n mchose.Board, err error) error {
		if err == nil {
			m.mc.Board = n
		}
		return err
	}
	keepMouse := func(m *Model, n mchose.Mouse, err error) error {
		if err == nil {
			m.mc.Mice[r.mice] = n
		}
		return err
	}
	var err error
	switch r.kind {
	case "effekt":
		names := aceEffects()
		i := slices.Index(names, b.EffectName())
		if enter {
			m.choose("Effekt der Ace 68 GT", names, b.EffectName(), func(m *Model, v string) error {
				m.mc.Board = m.mc.Board.WithEffect(mchose.Effects[slices.Index(names, v)].ID)
				return nil
			})
			return
		}
		n := len(names)
		*b = b.WithEffect(mchose.Effects[((max(i, 0)+one(d))%n+n)%n].ID)
	case "farbe":
		if enter {
			m.pick("Farbe der Ace 68 GT", b.Color(), false, func(m *Model, c keyboard.RGB) error {
				m.mc.Board = m.mc.Board.WithColor(c)
				return nil
			})
			return
		}
		h, sat, v := toHSV(b.Color())
		if sat < 0.05 {
			sat, v = 1, 1
		}
		*b = b.WithColor(hsv(frac(h+float64(clampStep(d, 1, 8))/72), sat, v))
	case "helligkeit":
		*b = b.WithBrightness(b.Brightness() + clampStep(d, 5, 20))
	case "tempo":
		*b = b.WithSpeed(b.Speed() + one(d))
	case "auswahl":
		m.mcWASD = !m.mcWASD
	case "punkt":
		if enter {
			m.ask("Auslösepunkt in mm", fmt.Sprintf("%.2f", float64(usual(at, b.Point))/100), func(m *Model, v string) error {
				x, err := hundredths(v)
				if err != nil {
					return err
				}
				n, err := m.mc.Board.WithPoint(at, x)
				if err == nil {
					m.mc.Board = n
				}
				return err
			})
			return
		}
		v := min(max(usual(at, b.Point)+clampStep(d, 5, 20), mchose.MinPoint), mchose.MaxPoint)
		err = keep(b.WithPoint(at, v))
	case "rapid":
		*b = b.WithRapidOn(at, !usual(at, b.RapidOn))
	case "weg":
		if enter {
			m.ask("Rapid Trigger in mm", fmt.Sprintf("%.2f", usual(at, b.Rapid)/100), func(m *Model, v string) error {
				x, err := hundredths(v)
				if err != nil {
					return err
				}
				n, err := m.mc.Board.WithRapid(at, x)
				if err == nil {
					m.mc.Board = n
				}
				return err
			})
			return
		}
		v := min(max(int(usual(at, b.Rapid)+0.5)+clampStep(d, 1, 10), mchose.MinRapid), mchose.MaxRapid)
		err = keep(b.WithRapid(at, v))
	case "rate":
		if d != 0 {
			err = keep(b.WithRate(next(mchose.BoardRates, b.Rate(), d)))
		}
	case "win":
		*b = b.WithWinLock(!b.WinLock())
	case "stufe":
		if d != 0 {
			n, e := ms.WithActive(min(max(ms.Active()+one(d), 0), ms.Set.Stages()-1))
			err = keepMouse(m, n, e)
		}
	case "dpi":
		if enter {
			m.ask("DPI der "+ms.Name, strconv.Itoa(ms.Set.DPI(ms.Active())), func(m *Model, v string) error {
				x, err := strconv.Atoi(strings.TrimSpace(v))
				if err != nil {
					return errors.New("bitte eine Zahl eingeben")
				}
				cur := m.mc.Mice[r.mice]
				n, err := cur.WithDPI(cur.Active(), x)
				return keepMouse(m, n, err)
			})
			return
		}
		v := min(max(ms.Set.DPI(ms.Active())+clampStep(d, 50, 500), mchose.MinDPI), ms.MaxDPI)
		n, e := ms.WithDPI(ms.Active(), v)
		err = keepMouse(m, n, e)
	case "mrate":
		if d != 0 {
			n, e := ms.WithRate(next(mchose.Rates, ms.Rate(), d))
			err = keepMouse(m, n, e)
		}
	}
	if err != nil {
		m.fail(err)
	}
}

func (s screen) viewMchose() (string, string) {
	help := "↑↓ wählen · ←→ ändern · Enter öffnen · u zurück · Esc Start"
	if s.modal() {
		return s.under("", "", "")
	}
	if s.mc.Empty() {
		if s.mcerr != nil {
			return "\n  " + alarm.Render(s.mcerr.Error()), help
		}
		return "\n  " + plain.Render("Kein MCHOSE-Gerät angesteckt."), help
	}
	b := s.mc.Board
	at := s.mcKeys()
	mixed := func(f func(int) float64) string {
		for _, k := range at {
			if f(k) != usual(at, f) {
				return dim.Render("  nicht bei allen gleich")
			}
		}
		return ""
	}
	var out []string
	gap := func() {
		if s.H >= 24 && len(out) > 0 {
			out = append(out, "")
		}
	}
	unused := func(used bool) string {
		if used {
			return ""
		}
		return dim.Render("  ohne Wirkung")
	}
	for i, r := range s.mcRows() {
		ms := s.mc.Mice[r.mice]
		add := func(name, value string) { out = append(out, s.row(i, name, value)) }
		switch r.kind {
		case "effekt":
			out = append(out, s.acc.Bold(true).Render("ACE 68 GT")+dim.Render(fmt.Sprintf("  Speicherplatz %d", b.Profile+1)))
			add("Licht", s.arrows(i, b.EffectName()))
		case "farbe":
			add("Farbe", swatch(b.Color(), 6)+plain.Render(" "+b.Color().String())+unused(aceHasColor(b.Effect())))
		case "helligkeit":
			add("Helligkeit", s.bar(i, b.Brightness(), 100, 20, false))
		case "tempo":
			add("Tempo", s.arrows(i, fmt.Sprintf("%d von 5", b.Speed()+1))+unused(b.Effect() != 3 && b.Effect() != 2 && b.Effect() != mchose.EffectCustom))
		case "auswahl":
			name := "alle Tasten"
			if s.mcWASD {
				name = "nur WASD"
			}
			add("Gilt für", s.arrows(i, name))
		case "punkt":
			add("Auslösepunkt", s.arrows(i, fmt.Sprintf("%.2f mm", float64(usual(at, b.Point))/100))+mixed(func(k int) float64 { return float64(b.Point(k)) }))
		case "rapid":
			add("Rapid Trigger", s.toggle(usual(at, b.RapidOn))+mixed(func(k int) float64 {
				if b.RapidOn(k) {
					return 1
				}
				return 0
			}))
		case "weg":
			add("RT-Weg", s.arrows(i, fmt.Sprintf("%.2f mm", usual(at, b.Rapid)/100))+mixed(b.Rapid))
		case "rate":
			add("Abtastrate", s.arrows(i, fmt.Sprintf("%d Hz", b.Rate())))
		case "win":
			add("Win-Sperre", s.toggle(b.WinLock()))
		case "stufe":
			gap()
			akku := fmt.Sprintf("  Akku %d %%", ms.Battery)
			if ms.Charging {
				akku += ", lädt"
			}
			if ms.Wired {
				akku += ", am Kabel"
			}
			out = append(out, s.acc.Bold(true).Render(strings.ToUpper(ms.Name))+dim.Render(akku))
			add("DPI-Stufe", s.arrows(i, fmt.Sprintf("%d von %d", ms.Active()+1, ms.Set.Stages())))
		case "dpi":
			add("DPI", s.arrows(i, strconv.Itoa(ms.Set.DPI(ms.Active()))))
		case "mrate":
			add("Abtastrate", s.arrows(i, fmt.Sprintf("%d Hz", ms.Rate())))
		}
	}
	if s.mcerr != nil {
		out = append(out, "  "+alarm.Render(strings.ReplaceAll(s.mcerr.Error(), "\n", ", ")))
	}
	return strings.Join(out, "\n"), help
}

func (s screen) mchoseShort() string {
	if s.mc.Empty() {
		return s.absent(s.mcerr)
	}
	var names []string
	if s.mc.HasBoard {
		names = append(names, "Ace 68")
	}
	for i := range s.mc.N {
		names = append(names, strings.Fields(s.mc.Mice[i].Name)[0])
	}
	return s.present(strings.Join(names, ", "))
}
