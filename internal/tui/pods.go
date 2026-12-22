package tui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"gear/internal/pods"
)

// Bereich KOPFHÖRER: AirPods verbinden, Akku, Geraeuschmodus.

type podsMsg struct {
	list []pods.Device
	err  error
}
type dialMsg struct {
	path string
	s    *pods.Session
	err  error
}
type podStateMsg struct {
	s     *pods.Session
	state pods.State
	err   error
}

// link ist die offene Verbindung zu den Kopfhoerern, die gerade laufen.
type link struct {
	path    string
	s       *pods.Session
	state   pods.State
	err     error
	dialing bool
	again   time.Time // nach einem Fehler nicht sofort neu versuchen
}

func listPods() tea.Msg {
	l, err := pods.List()
	return podsMsg{l, err}
}

func waitPods(s *pods.Session) tea.Cmd {
	return func() tea.Msg {
		st, err := s.Next()
		return podStateMsg{s, st, err}
	}
}

func (m Model) livePods() *pods.Device {
	if i := slices.IndexFunc(m.pods, func(d pods.Device) bool { return d.Connected }); i >= 0 {
		return &m.pods[i]
	}
	return nil
}

func (m *Model) gotPods(msg podsMsg) tea.Cmd {
	m.pods, m.poderr = msg.list, msg.err
	if m.tab == tabPods {
		m.row = min(m.row, m.podRows()-1)
	}
	d := m.livePods()
	if m.link.s != nil && (d == nil || d.Path != m.link.path) {
		_ = m.link.s.Close()
		m.link = link{}
	}
	if d == nil || m.link.s != nil || m.link.dialing || time.Now().Before(m.link.again) {
		return nil
	}
	m.link = link{path: d.Path, dialing: true, err: m.link.err}
	dev := *d
	return func() tea.Msg {
		s, err := pods.Dial(dev)
		return dialMsg{dev.Path, s, err}
	}
}

func (m *Model) dialed(msg dialMsg) tea.Cmd {
	if msg.err != nil {
		m.link = link{path: msg.path, err: msg.err, again: time.Now().Add(10 * time.Second)}
		return nil
	}
	m.link = link{path: msg.path, s: msg.s}
	return waitPods(msg.s)
}

func (m *Model) podState(msg podStateMsg) tea.Cmd {
	if msg.s != m.link.s { // schon getrennt
		return nil
	}
	if msg.err != nil {
		_ = msg.s.Close()
		m.link = link{path: m.link.path, again: time.Now().Add(3 * time.Second)}
		return nil
	}
	m.link.state = msg.state
	return waitPods(msg.s)
}

// podRows: eine Zeile je Kopfhoerer, darunter der Modus.
func (m Model) podRows() int { return max(len(m.pods), 1) + 1 }

func (m *Model) setPodMode(mode pods.Mode) {
	if m.link.s == nil {
		m.say("Erst verbinden.")
		return
	}
	if err := m.link.s.Set(mode); err != nil {
		m.fail(err)
		return
	}
	m.say("Modus: " + mode.String())
}

func (m *Model) keyPods(s string) tea.Cmd {
	if m.move(s, m.podRows()) || len(m.pods) == 0 {
		return nil
	}
	d := dir(s)
	if m.row < len(m.pods) {
		if s != "enter" {
			return nil
		}
		if m.busy {
			m.say("Einen Moment, bin noch beschäftigt …")
			return nil
		}
		m.busy = true
		dev := m.pods[m.row]
		if dev.Connected {
			m.say("Trenne …")
			return func() tea.Msg { return doneMsg{err: dev.Disconnect(), note: dev.Name + " getrennt."} }
		}
		m.say("Verbinde …")
		return func() tea.Msg { return doneMsg{err: dev.Connect(), note: dev.Name + " verbunden."} }
	}
	modes := m.link.state.Modes()
	i := slices.Index(modes, m.link.state.Mode)
	switch {
	case d != 0:
		m.setPodMode(modes[min(max(i+one(d), 0), len(modes)-1)])
	case s == "enter":
		var names []string
		for _, x := range modes {
			names = append(names, x.String())
		}
		m.choose("Modus", names, m.link.state.Mode.String(), func(m *Model, v string) error {
			m.setPodMode(modes[slices.Index(names, v)])
			return nil
		})
	}
	return nil
}

func (s screen) viewPods() (string, string) {
	help := "↑↓ wählen · Enter verbinden/öffnen · ←→ Modus · Esc Start"
	if s.poderr != nil {
		return "\n  " + alarm.Render(s.poderr.Error()), help
	}
	if len(s.pods) == 0 {
		return "\n  " + plain.Render("Keine AirPods gekoppelt.") + "\n\n  " +
			dim.Render("Case öffnen und die Taste hinten halten, bis es weiß blinkt.") + "\n  " +
			dim.Render("Max: die Taste für Geräusche halten, bis es weiß blinkt.") + "\n  " +
			dim.Render("Dann in den Einstellungen unter Bluetooth auf Pair klicken."), help
	}
	if s.modal() {
		return s.under("", "", "")
	}
	var out []string
	for i, d := range s.pods {
		state := dim.Render("getrennt")
		if d.Connected {
			state = good.Render("● ") + plain.Render("verbunden")
		}
		out = append(out, s.row(i, pad(d.Name, min(len([]rune(d.Name)), 20)), state))
	}
	d := s.livePods()
	if d == nil {
		return strings.Join(append(out, "", "  "+dim.Render("Akku und Modus erscheinen, sobald sie verbunden sind.")), "\n"), help
	}
	mode := s.link.state.Mode
	text := dim.Render("wird gelesen …")
	if mode != 0 {
		text = s.arrows(len(s.pods), mode.String())
	}
	out = append(out, s.row(len(s.pods), "Modus", text), "")
	for _, p := range s.link.state.Parts {
		if p.Away {
			out = append(out, "  "+dim.Render(pad(p.Name, 10)+"nicht erreichbar"))
			continue
		}
		n := min((p.Level+5)/10, 10)
		st := good
		if p.Level <= 20 && !p.Charging {
			st = alarm
		}
		l := "  " + plain.Render(pad(p.Name, 10)) + st.Render(strings.Repeat("━", n)) + faint.Render(strings.Repeat("━", 10-n)) + plain.Render(fmt.Sprintf(" %d %%", p.Level))
		if p.Charging {
			l += good.Render("  lädt")
		}
		out = append(out, l)
	}
	if len(s.link.state.Parts) == 0 && d.Battery >= 0 {
		out = append(out, "  "+plain.Render(fmt.Sprintf("Akku %d %%", d.Battery)))
	}
	if s.link.err != nil {
		out = append(out, "", "  "+alarm.Render(s.link.err.Error()))
	}
	return strings.Join(out, "\n"), help
}

func (s screen) podsShort() string {
	d := s.livePods()
	if d == nil {
		if len(s.pods) == 0 {
			return dim.Render("○ nicht gekoppelt")
		}
		return dim.Render("○ getrennt")
	}
	low := d.Battery
	for _, p := range s.link.state.Parts {
		if !p.Away && p.Name != "Case" && (low < 0 || p.Level < low) {
			low = p.Level
		}
	}
	if low < 0 {
		return s.present("verbunden")
	}
	return s.present(fmt.Sprintf("Akku %d %%", low))
}
