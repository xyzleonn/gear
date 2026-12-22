package tui

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"gear/internal/aura"
	"gear/internal/hidraw"
	"gear/internal/mouse"
	"gear/internal/preset"
)

// Die Startseite: Logo und eine Auswahl der Bereiche mit ihrem Stand.

var logo = []string{
	` ██████╗ ███████╗ █████╗ ██████╗ `,
	`██╔════╝ ██╔════╝██╔══██╗██╔══██╗`,
	`██║  ███╗█████╗  ███████║██████╔╝`,
	`██║   ██║██╔══╝  ██╔══██║██╔══██╗`,
	`╚██████╔╝███████╗██║  ██║██║  ██║`,
	` ╚═════╝ ╚══════╝╚═╝  ╚═╝╚═╝  ╚═╝`,
}

type entry struct {
	name, desc string
	tab        int
	state      func(screen) string
}

var entries = []entry{
	{"Übersicht", "alle Geräte, Ton, Temperaturen", tabOverview, func(s screen) string {
		for _, t := range s.sys.temps {
			if t.Name == "Prozessor" {
				return dim.Render(fmt.Sprintf("  Prozessor %d °C", t.C))
			}
		}
		return ""
	}},
	{"Szenen", "alles zusammen umstellen", tabScenes, func(s screen) string {
		return dim.Render(fmt.Sprintf("  %d Szenen", len(s.scenes.Scenes)))
	}},
	{"Licht", "Effekte, Farben, einzelne Tasten", tabLight, func(s screen) string {
		if s.kb == nil {
			return s.absent(s.kerr)
		}
		return s.present(s.effect().Name)
	}},
	{"Tastatur", "Auslösepunkt, Rapid Trigger, Tasten", tabTrigger, func(s screen) string {
		if s.kb == nil {
			return s.absent(s.kerr)
		}
		if s.kb.ace {
			return s.present("Ace 68 GT")
		}
		return s.present("RS6 Plus")
	}},
	{"Maus", "DPI, Abtastrate, Tasten", tabMouse, func(s screen) string {
		if s.ms == nil {
			return s.absent(s.merr)
		}
		return s.present(fmt.Sprintf("%s, Akku %d %%", s.mouseName(), s.ms.info.Battery))
	}},
	{"MCHOSE", "Ace 68 GT, A7 V2 Ultra, L7 Pro", tabMchose, screen.mchoseShort},
	{"PC-Licht", "Lüfter und Streifen am Mainboard", tabBoard, func(s screen) string {
		return s.present(aura.EffectByID(s.board.Effect).Name)
	}},
	{"Kopfhörer", "AirPods: Akku und Geräuschmodus", tabPods, screen.podsShort},
	{"Laufwerke", "USB-Sticks und Speicherkarten", tabDrives, func(s screen) string {
		n := 0
		for _, d := range s.drives {
			if d.Size > 0 {
				n++
			}
		}
		if n == 0 {
			return dim.Render("○ nichts eingesteckt")
		}
		return s.present(fmt.Sprintf("%d eingesteckt", n))
	}},
	{"Extras", "SOCD, Win-Sperre, Totzonen", tabExtras, func(s screen) string {
		if s.kb == nil {
			return s.absent(s.kerr)
		}
		if s.socdOn() {
			return amber.Render("● ") + plain.Render("SOCD an")
		}
		return s.present("SOCD aus")
	}},
	{"Presets", "fertig für Spiel und Arbeit", tabPresets, func(s screen) string {
		return dim.Render(fmt.Sprintf("  %d zur Auswahl", len(preset.All)))
	}},
	{"Profile", "eigene speichern und laden", tabProfiles, func(s screen) string {
		return dim.Render(fmt.Sprintf("  %d gespeichert", len(s.profiles)))
	}},
}

// entries: Mainboard und MCHOSE stehen nur da, wenn es sie gibt.
func (m Model) entries() []entry {
	return slices.DeleteFunc(slices.Clone(entries), func(e entry) bool {
		return e.tab == tabBoard && m.board == nil || e.tab == tabMchose && m.mc.Empty() && m.mcerr == nil
	})
}

func (s screen) present(text string) string { return good.Render("● ") + plain.Render(text) }

func (s screen) absent(err error) string {
	if err == nil {
		return dim.Render("○ lese …")
	}
	if errors.Is(err, mouse.ErrAsleep) {
		return faint.Render("○ ") + dim.Render("schläft")
	}
	if errors.Is(err, hidraw.ErrNotFound) {
		return faint.Render("○ ") + dim.Render("nicht angeschlossen")
	}
	return faint.Render("○ ") + dim.Render("nicht erreichbar")
}

func (m Model) keyHome(s string) Model {
	switch s {
	case "up":
		m.at = (m.at + len(m.entries()) - 1) % len(m.entries())
	case "down", "tab":
		m.at = (m.at + 1) % len(m.entries())
	case "enter", "right", "space":
		m.open(m.entries()[m.at].tab)
	default:
		if len(s) == 1 && s[0] >= '1' && int(s[0]-'1') < len(m.entries()) {
			m.at = int(s[0] - '1')
			m.open(m.entries()[m.at].tab)
		}
	}
	return m
}

func (s screen) viewHome() (string, string) {
	var out []string
	mid := func(l string) { out = append(out, strings.Repeat(" ", max((s.W-ansi.StringWidth(l))/2, 0))+l) }
	roomy := s.H >= 9+2*len(s.entries())
	if roomy {
		out = append(out, "")
	}
	// Farbverlauf in der Akzentfarbe von oben hell nach unten satt
	for i, l := range logo {
		mid(lipgloss.NewStyle().Foreground(lipgloss.Color(scale(s.accent, 1-0.09*float64(i)).String())).Render(l))
	}
	if len(logo)+2+len(s.entries()) <= s.H {
		mid(dim.Render("deine Geräte an einem Ort"))
	}
	out = append(out, "")
	const w = 76
	for i, e := range s.entries() {
		mark, name, desc := "  ", plain, faint
		if i == s.at {
			mark, name, desc = s.acc.Render("▌ "), strong, dim
		}
		l := mark + s.acc.Render(fmt.Sprintf("%2d", i+1)) + "  " + name.Render(pad(e.name, 11)) + desc.Render(pad(e.desc, 36))
		mid(s.zones.mark(fmt.Sprint("home:", i), pad(l+e.state(s), w)))
		if roomy {
			out = append(out, "")
		}
	}
	return strings.Join(out, "\n"), "↑↓ wählen · Enter öffnen · s SOCD · F5 neu lesen · q beenden"
}
