package tui

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"gear/internal/hidraw"
	"gear/internal/keyboard"
	"gear/internal/mouse"
	"gear/internal/preset"
)

const (
	minW, minH = 80, 24
	maxW, maxH = 118, 32
	keysW      = 64 // Breite der gezeichneten Tastatur
)

func fg(hex string) lipgloss.Style { return lipgloss.NewStyle().Foreground(lipgloss.Color(hex)) }

var (
	dim    = fg("#7f8490")
	faint  = fg("#4a4e59")
	plain  = fg("#d8dbe2")
	strong = fg("#ffffff").Bold(true)
	good   = fg("#7ee2a0")
	alarm  = fg("#ff6b6b")
	amber  = fg("#ffc35a")
)

// screen buendelt, was beim Zeichnen gebraucht wird.
type screen struct {
	Model
	accent keyboard.RGB
	acc    lipgloss.Style
	W, H   int // Innenmasse des Rahmens
}

// accentColor folgt der Tastaturfarbe, immer hell genug zum Lesen.
func (m Model) accentColor() keyboard.RGB {
	c := keyboard.RGB{255, 95, 135}
	if m.kb == nil || m.kb.Light.Effect() == 0 {
		return c
	}
	l := keyboard.RGB(m.kb.Light.Color())
	switch e := m.kb.Light.Effect(); {
	case e == keyboard.EffectCustom:
		l = m.kb.Colors[keyboard.Cols*2+1] // Taste A
	case !m.effect().Color:
		return c
	}
	h, s, _ := toHSV(l)
	if s < 0.15 {
		return keyboard.RGB{225, 230, 240}
	}
	if h > 0.58 && h < 0.80 { // Blau und Violett aufhellen
		return hsv(h, min(s, 0.55), 1)
	}
	return hsv(h, min(s, 0.75), 1)
}

func (m Model) View() tea.View {
	m.zones.reset()
	w, h := min(max(m.w, minW), maxW), min(max(m.h, minH), maxH)
	s := screen{Model: m, W: w - 4, H: h - 5}
	s.accent = m.accentColor()
	s.acc = fg(s.accent.String())
	out := s.render()
	if m.w < minW || m.h < minH {
		out = fmt.Sprintf("Fenster zu klein: %d×%d\nMindestens %d×%d nötig.\nq beendet.", m.w, m.h, minW, minH)
	} else if m.w > w || m.h > h {
		out = lipgloss.Place(m.w, m.h, lipgloss.Center, lipgloss.Center, out)
	}
	v := tea.NewView(m.zones.scan(out))
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	v.ReportFocus = true
	v.WindowTitle = "gear"
	return v
}

// pad bringt eine Zeile genau auf Breite w.
func pad(s string, w int) string {
	n := ansi.StringWidth(s)
	if n > w {
		return ansi.Truncate(s, w, "…")
	}
	return s + strings.Repeat(" ", w-n)
}

func (s screen) render() string {
	edge := faint.Render
	var b strings.Builder
	// Kopf: Name links, Geraete rechts
	name := s.zones.mark("start", s.acc.Bold(true).Render("GEAR")) + s.socdChip()
	dev := s.devices(s.W - ansi.StringWidth(name) - 4)
	fill := s.W - ansi.StringWidth(name) - ansi.StringWidth(dev) - 3
	b.WriteString(edge("╭─ ") + name + " " + edge(strings.Repeat("─", max(fill, 0))) + " " + dev + edge(" ╮") + "\n")

	var body, help string
	if s.help {
		body, help = s.viewHelp(), "beliebige Taste schließt"
	} else {
		body, help = s.body()
	}
	lines := []string{s.tabBar(), ""}
	if s.home && !s.help {
		lines[0] = ""
	}
	bl := strings.Split(strings.TrimRight(body, "\n"), "\n")
	for i := range s.H {
		l := ""
		if i < len(bl) {
			l = bl[i]
		}
		lines = append(lines, l)
	}
	lines = append(lines, s.keysHelp(help))
	for _, l := range lines {
		b.WriteString(edge("│ ") + pad(l, s.W) + edge(" │") + "\n")
	}

	mark, st := "✓ ", good
	switch {
	case s.bad:
		mark, st = "✗ ", alarm
	case s.busy || s.dirtyKb || s.dirtyMs || s.dirtyBd || s.dirtyMc:
		mark, st = "… ", s.acc
	}
	status := ansi.Truncate(strings.ReplaceAll(s.status, "\n", "; "), s.W-14, "…")
	hint := s.zones.mark("help", dim.Render("? Hilfe"))
	fill = s.W - ansi.StringWidth(mark+status) - 10
	b.WriteString(edge("╰─ ") + st.Render(mark+status) + " " + edge(strings.Repeat("─", max(fill, 0))) + " " + hint + edge(" ╯"))
	return b.String()
}

// socdChip ist der Schnellschalter, in jedem Bereich sichtbar.
func (s screen) socdChip() string {
	if s.kb == nil && !s.mc.HasBoard {
		return ""
	}
	st, text := lipgloss.NewStyle().Foreground(lipgloss.Color("#b9bdc7")).Background(lipgloss.Color("#2b2e36")), " s SOCD aus "
	if s.socdOn() {
		st, text = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#101014")).Background(lipgloss.Color("#ffc35a")), " s SOCD AN "
	}
	return "  " + s.zones.mark("socd", st.Render(text))
}

// devices nennt rechts oben, was gerade angeschlossen ist und antwortet. Wird
// es eng, fallen erst die Akkubalken weg, dann die Prozente, dann ganze Namen.
func (s screen) devices(room int) string {
	if s.kb == nil && s.ms == nil && s.mc.Empty() {
		if s.busy {
			return dim.Render("lese …")
		}
		return dim.Render("○ kein Gerät angeschlossen")
	}
	const bars, percent, names = 0, 1, 2
	list := func(level int) []string {
		var out []string
		add := func(name string) { out = append(out, good.Render("●")+plain.Render(" "+name)) }
		battery := func(n int, charging bool) {
			st, l := good, ""
			if n <= 20 {
				st = alarm
			}
			if level == bars {
				k := min(max((n+10)/20, 0), 5)
				l = " " + st.Render(strings.Repeat("━", k)) + faint.Render(strings.Repeat("━", 5-k))
			}
			if level <= percent {
				l += dim.Render(fmt.Sprintf(" %d%%", n))
			}
			if charging && level == bars {
				l += good.Render(" lädt")
			}
			out[len(out)-1] += l
		}
		if s.rs6() {
			add("RS6 Plus")
		}
		if s.mc.HasBoard {
			add("Ace 68 GT")
		}
		if s.ms != nil {
			add(s.mouseName())
			battery(s.ms.info.Battery, s.ms.info.Charging)
		}
		for i := range s.mc.N {
			add(s.mc.Mice[i].Name)
			battery(s.mc.Mice[i].Battery, s.mc.Mice[i].Charging)
		}
		return out
	}
	sep := faint.Render("  ·  ")
	for level := bars; level <= names; level++ {
		if l := strings.Join(list(level), sep); ansi.StringWidth(l) <= room {
			return l
		}
	}
	all := list(names)
	for n := len(all) - 1; n > 0; n-- {
		if l := strings.Join(all[:n], sep) + dim.Render(fmt.Sprintf("  +%d", len(all)-n)); ansi.StringWidth(l) <= room {
			return l
		}
	}
	return ansi.Truncate(all[0], max(room, 0), "…")
}

func (s screen) mouseName() string {
	if s.ms == nil || s.ms.info.CID == 2 && s.ms.info.MID == 44 {
		return "Fierce X"
	}
	return "Maus"
}

func (s screen) tabBar() string {
	if s.tab >= tabDrives {
		return s.acc.Bold(true).Render([]string{"LAUFWERKE", "KOPFHÖRER", "SZENEN", "ÜBERSICHT", "MCHOSE"}[s.tab-tabDrives])
	}
	var b strings.Builder
	for i, t := range s.tabs() {
		st := dim
		if i == s.tab {
			st = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#101014")).Background(lipgloss.Color(s.accent.String()))
		}
		b.WriteString(s.zones.mark(fmt.Sprint("tab:", i), st.Render(" "+t+" ")) + " ")
	}
	return b.String()
}

// keysHelp hebt die Tasten in "Taste Wirkung · Taste Wirkung" hervor.
func (s screen) keysHelp(h string) string {
	var out []string
	for part := range strings.SplitSeq(h, " · ") {
		k, v, _ := strings.Cut(part, " ")
		out = append(out, s.acc.Render(k)+" "+dim.Render(v))
	}
	return strings.Join(out, faint.Render(" · "))
}

func (s screen) body() (string, string) {
	if s.home {
		return s.viewHome()
	}
	switch s.tab {
	case tabLight:
		return s.viewLight()
	case tabTrigger:
		return s.viewTrigger()
	case tabMap:
		return s.viewMap()
	case tabMouse:
		return s.viewMouse()
	case tabExtras:
		return s.viewExtras()
	case tabPresets:
		return s.viewPresets()
	case tabBoard:
		return s.viewBoard()
	case tabDrives:
		return s.viewDrives()
	case tabPods:
		return s.viewPods()
	case tabScenes:
		return s.viewScenes()
	case tabOverview:
		return s.viewOverview()
	case tabMchose:
		return s.viewMchose()
	}
	return s.viewProfiles()
}

// ---- Bausteine

// widths: Breite von Name und Wert. Die Maus hat zwei Spalten nebeneinander.
func (s screen) widths() (name, value int) {
	if s.tab == tabMouse {
		return 15, 11
	}
	return 24, 22
}

// row zieht eine Punktlinie vom Namen zum Wert.
func (s screen) row(i int, name, value string) string {
	mark, st, dots := "  ", plain, faint
	if i == s.Model.row && s.onRows && !s.modal() {
		mark, st, dots = s.acc.Render("▌ "), strong, s.acc
	}
	w, _ := s.widths()
	n := max(w-ansi.StringWidth(name)-2, 0)
	return s.zones.mark(fmt.Sprint("row:", i), mark+st.Render(name)+" "+dots.Render(strings.Repeat("·", n))+" ") + value
}

// arrows stellt alle Regler in dieselbe Spalte.
func (s screen) arrows(i int, value string) string {
	_, w := s.widths()
	if n := ansi.StringWidth(value); n < w {
		value = strings.Repeat(" ", (w-n)/2) + value + strings.Repeat(" ", w-n-(w-n)/2)
	}
	return s.zones.mark(fmt.Sprint("less:", i), s.acc.Render("‹ ")) + plain.Render(value) + s.zones.mark(fmt.Sprint("more:", i), s.acc.Render(" ›"))
}

func (s screen) bar(i, v, hi, w int, off bool) string {
	n := (v*w + hi/2) / hi
	st := s.acc
	if off {
		st = dim
	}
	return s.zones.mark(fmt.Sprint("bar:", i), st.Render(strings.Repeat("━", n))+faint.Render(strings.Repeat("━", w-n))) + plain.Render(fmt.Sprintf(" %3d", v*100/hi)+" %")
}

func (s screen) toggle(on bool) string {
	if on {
		return good.Render("━━●") + plain.Render(" an")
	}
	return faint.Render("●━━") + dim.Render(" aus")
}

func swatch(c keyboard.RGB, w int) string {
	return lipgloss.NewStyle().Background(lipgloss.Color(c.String())).Render(strings.Repeat(" ", w))
}

// box zeichnet einen Rahmen mit Titel, Gesamtbreite w.
func (s screen) box(title string, lines []string, w int) string {
	out := faint.Render("╭ ") + s.acc.Bold(true).Render(title) + " " + faint.Render(strings.Repeat("─", max(w-4-ansi.StringWidth(title), 0))+"╮") + "\n"
	for _, l := range lines {
		out += faint.Render("│ ") + pad(l, w-4) + faint.Render(" │") + "\n"
	}
	return out + faint.Render("╰"+strings.Repeat("─", w-2)+"╯")
}

// window waehlt den sichtbaren Ausschnitt, der at enthaelt.
func window(n, at, size int) (from, to int) {
	from = min(max(at-size/2, 0), max(n-size, 0))
	return from, min(from+size, n)
}

func beside(a string, w int, b string) string {
	x, y := strings.Split(a, "\n"), strings.Split(b, "\n")
	var out []string
	for i := range max(len(x), len(y)) {
		l, r := "", ""
		if i < len(x) {
			l = x[i]
		}
		if i < len(y) {
			r = y[i]
		}
		out = append(out, pad(l, w)+r)
	}
	return strings.Join(out, "\n")
}

func (s screen) missing(err error) (string, string) {
	if err == nil {
		return "\n  " + dim.Render("Lese Gerät …"), "F5 neu lesen · q beenden"
	}
	if errors.Is(err, hidraw.ErrNotFound) {
		who, _, _ := strings.Cut(err.Error(), ":")
		if s.mcerr != nil && who == "Tastatur" { // die Ace ist da, antwortet aber nicht
			return "\n  " + alarm.Render(s.mcerr.Error()), "F5 neu lesen · q beenden"
		}
		return "\n  " + dim.Render(who+" nicht angeschlossen."), "F5 neu lesen · q beenden"
	}
	return "\n  " + alarm.Render(err.Error()), "F5 neu lesen · q beenden"
}

// ---- Tastatur

// keyColor ist die Farbe einer Taste in der Vorschau.
func (s screen) keyColor(k keyboard.Key) keyboard.RGB {
	if s.picker != nil && s.picker.live {
		return s.picker.c
	}
	l := s.kb.Light.WithEffect(similar(s.kb.Light.Effect()))
	var c keyboard.RGB
	switch {
	case l.Effect() == 0:
		return keyboard.RGB{38, 40, 46}
	case l.Effect() == keyboard.EffectCustom:
		c = s.kb.Colors[k.Slot()]
	default:
		c = effectColor(l, k, float64(s.frame)*frameTime.Seconds())
	}
	return lit(c, l.Brightness())
}

// lit mischt die Farbe nach Helligkeit mit der dunklen Tastenkappe.
func lit(c keyboard.RGB, brightness byte) keyboard.RGB {
	for i := range c {
		c[i] = byte(38 + (int(c[i])-38)*int(brightness)/100)
	}
	return c
}

func ink(c keyboard.RGB) string {
	if int(c[0])*299+int(c[1])*587+int(c[2])*114 > 130000 {
		return "#101014"
	}
	return "#f4f5f8"
}

// marked: Tasten, auf die sich eine Aenderung gerade auswirkt.
func (s screen) marked(k keyboard.Key) bool {
	here := k == s.cursor()
	switch s.tab {
	case tabMap:
		return here
	case tabPresets:
		return false
	case tabLight:
		here = here && s.Model.row == 5
	}
	return s.picked[k.Slot()] || here && s.onRows && len(s.picked) == 0
}

// drawKeyboard zeichnet Tasten mit dunkler Unterkante. value fuellt die
// zweite Zeile, nil laesst sie leer. Markierte Tasten haben eine helle Kappe,
// die Taste unter dem Cursor ist ganz weiss.
func (s screen) drawKeyboard(color func(keyboard.Key) keyboard.RGB, value func(keyboard.Key) (string, bool), tall bool) string {
	var rows []string
	for r, row := range keyboard.Layout {
		var top, mid, low strings.Builder
		for i, k := range row {
			c := color(k)
			face := lipgloss.NewStyle().Background(lipgloss.Color(c.String())).Foreground(lipgloss.Color(ink(c)))
			side := scale(c, 0.72)
			foot := lipgloss.NewStyle().Background(lipgloss.Color(side.String())).Foreground(lipgloss.Color(ink(side)))
			text, under := "", false
			if value != nil {
				text, under = value(k)
			}
			white := lipgloss.NewStyle().Background(lipgloss.Color("#ffffff")).Foreground(lipgloss.Color("#101014")).Bold(true)
			if s.marked(k) {
				face = white
				if text == "" && s.tab == tabLight {
					text = "●"
				}
			}
			if k == s.cursor() && !s.onRows && s.tab != tabPresets {
				face, foot = white, white
			}
			w := k.Width - 1
			id := fmt.Sprint("key:", r*100+i)
			top.WriteString(s.zones.mark(id, face.Render(fit(k.Label, w))) + " ")
			mid.WriteString(s.zones.mark(id, face.Render(strings.Repeat(" ", w))) + " ")
			low.WriteString(s.zones.mark(id, foot.Underline(under).Render(fit(text, w))) + " ")
		}
		rows = append(rows, top.String())
		if tall {
			rows = append(rows, mid.String())
		}
		rows = append(rows, low.String())
	}
	return strings.Join(rows, "\n")
}

// fit zentriert und kuerzt auf Breite w.
func fit(s string, w int) string {
	r := []rune(s)
	if len(r) > w {
		r = r[:w]
	}
	left := (w - len(r)) / 2
	return strings.Repeat(" ", left) + string(r) + strings.Repeat(" ", w-len(r)-left)
}

// tall: genug Platz fuer dreizeilige Tasten.
func (s screen) tall() bool { return s.H >= 25 }

// under setzt den unteren Teil: ein offenes Fenster ersetzt die Regler.
func (s screen) under(top, controls, help string) (string, string) {
	if s.modal() {
		used := 0
		if top != "" {
			used = strings.Count(top, "\n") + 2
			top += "\n\n"
		}
		box, h := s.viewModal(s.H - used)
		return top + box, h
	}
	if top != "" {
		top += "\n\n"
	}
	return top + controls, help
}

func (s screen) viewLight() (string, string) {
	if s.kb == nil {
		return s.missing(s.kerr)
	}
	l := s.kb.Light
	e := s.effect()
	note := func(used bool) string {
		if used {
			return ""
		}
		return dim.Render("  ohne Wirkung")
	}
	c := keyboard.RGB(l.Color())
	theme := "eigene Farben"
	if s.theme >= 0 {
		theme = preset.Themes[s.theme].Name
	}
	controls := strings.Join([]string{
		s.row(0, "Effekt", s.arrows(0, e.Name)),
		s.row(1, "Farbe", swatch(c, 6)+plain.Render(" "+c.String())+note(e.Color)),
		s.row(2, "Helligkeit", s.bar(2, int(l.Brightness()), 100, 20, false)),
		s.row(3, "Tempo", s.bar(3, int(l.Speed()), 255, 20, !e.Speed)+note(e.Speed)),
		s.row(4, "Farbthema", s.arrows(4, theme)),
		s.row(5, "Einzeln färben", swatch(s.kb.Colors[s.targets()[0].Slot()], 6)+plain.Render(" "+s.selection())),
	}, "\n")
	help := "↑↓ wählen · ←→ ändern · Enter öffnen · u zurück · Tab Bereich"
	if !s.onRows {
		help = "Pfeile bewegen · Leer markieren · f färben · Esc leeren · ↓ Regler"
	}
	body, help := s.under(s.drawKeyboard(s.keyColor, nil, s.tall()), controls, help)
	if s.W < keysW+36 {
		return body, help
	}
	var items []string
	at := slices.IndexFunc(s.effects(), func(x keyboard.Effect) bool { return x.ID == l.Effect() })
	from, to := window(len(s.effects()), at, s.H-3)
	for i := from; i < to; i++ {
		n := "  " + dim.Render(s.effects()[i].Name)
		if i == at {
			n = s.acc.Render("▌ ") + strong.Render(s.effects()[i].Name)
		}
		items = append(items, s.zones.mark(fmt.Sprint("effect:", i), pad(n, 28)))
	}
	return beside(body, keysW+4, s.box("EFFEKTE", items, 32)), help
}

// short kuerzt eine Belegung fuer die Tastenkappe.
func short(a keyboard.Action) string {
	n := a.String()
	switch n {
	case "durchreichen":
		return "·"
	case "none":
		return "–"
	}
	if strings.HasPrefix(n, "spezial:") {
		return "✱"
	}
	return n
}

// depthColor: rot loest frueh aus, blau tief.
func depthColor(v uint16) keyboard.RGB {
	f := math.Sqrt(min(max((mm(v)-0.1)/3.2, 0), 1))
	return hsv(f*0.7, 0.55, 0.62)
}

func (s screen) viewTrigger() (string, string) {
	if s.kb == nil {
		return s.missing(s.kerr)
	}
	color := func(k keyboard.Key) keyboard.RGB {
		if _, locked := s.kb.Pairs.Find(k.Slot()); locked {
			return keyboard.RGB{74, 78, 89}
		}
		return depthColor(s.kb.Travel[k.Slot()])
	}
	value := func(k keyboard.Key) (string, bool) {
		return fmt.Sprintf("%.1f", mm(s.kb.Travel[k.Slot()])), s.kb.Rapid[k.Slot()].On
	}
	keys := s.targets()
	i := keys[0].Slot()
	rt := s.kb.Rapid[i]
	// "gemischt" zeigt an, dass die Auswahl verschiedene Werte hat.
	mixed := func(v func(int) any, text string) string {
		for _, k := range keys {
			if v(k.Slot()) != v(i) {
				return text + " gemischt"
			}
		}
		return text
	}
	path := func(row int, get func(int) uint16) string {
		if !rt.On {
			return s.arrows(row, "–")
		}
		return s.arrows(row, mixed(func(j int) any { return get(j) }, fmt.Sprintf("%.2f mm", mm(get(i)))))
	}
	rapid := s.toggle(rt.On)
	if mixed(func(j int) any { return s.kb.Rapid[j].On }, "") != "" {
		rapid = amber.Render("gemischt")
	}
	controls := strings.Join([]string{
		s.row(0, "Gilt für", s.arrows(0, s.selection())),
		s.row(1, "Auslösepunkt", s.arrows(1, mixed(func(j int) any { return s.kb.Travel[j] }, fmt.Sprintf("%.2f mm", mm(s.kb.Travel[i]))))),
		s.row(2, "Rapid Trigger", rapid),
		s.row(3, "  beim Drücken", path(3, func(j int) uint16 { return s.kb.Rapid[j].Press })),
		s.row(4, "  beim Loslassen", path(4, func(j int) uint16 { return s.kb.Rapid[j].Release })),
		"", s.triggerNote(keys),
	}, "\n")
	help := "↑↓ wählen · ←→ ändern · Enter eingeben · a alle · w WASD · u zurück"
	if !s.onRows {
		help = "Leer markieren · + tiefer · - höher · r RT · a alle · w WASD · Enter Regler"
	}
	board := s.drawKeyboard(color, value, s.tall())
	wide := s.W >= keysW+36
	groups := s.groupLines(28)
	if room := s.H - strings.Count(board+controls, "\n") - 5; !wide && !s.modal() && room > 0 {
		lines := s.groupLines(s.W)
		controls += "\n\n" + strings.Join(lines[:min(len(lines), room)], "\n")
	}
	body, help := s.under(board, controls, help)
	if !wide {
		return body, help
	}
	if n := s.H - 2; len(groups) > n {
		groups = append(groups[:n-1], dim.Render("…"))
	}
	return beside(body, keysW+4, s.box("GLEICHE WERTE", groups, 32)), help
}

// triggerNote erklaert die Farben oder die Sperre durch ein Tastenpaar.
func (s screen) triggerNote(keys []keyboard.Key) string {
	for _, k := range keys {
		p, ok := s.kb.Pairs.Find(k.Slot())
		if !ok {
			continue
		}
		other := p.A()
		if other == k.Slot() {
			other = p.B()
		}
		name := "?"
		for _, x := range keyboard.Layout[other/keyboard.Cols] {
			if x.Slot() == other {
				name = x.Label
			}
		}
		return amber.Render(fmt.Sprintf("  %s: %s mit %s, Wege gesperrt.", k.Label, p.Name(), name)) + dim.Render(" s schaltet SOCD um")
	}
	leg := "  "
	for _, v := range []uint16{200, 1000, 2000, 3300} {
		leg += swatch(depthColor(v), 2) + dim.Render(fmt.Sprintf(" %.1f  ", mm(v)))
	}
	return leg + dim.Underline(true).Render("0.0") + dim.Render(" Rapid Trigger  ") + swatch(keyboard.RGB{74, 78, 89}, 2) + dim.Render(" gesperrt")
}

// groupLines listet Tasten mit gleichen Werten. Ein Klick waehlt sie aus.
func (s screen) groupLines(w int) []string {
	var out []string
	for n, g := range s.alikes() {
		var names []string
		for _, k := range g.keys {
			names = append(names, k.Label)
		}
		head := fmt.Sprintf(" %.2f mm", mm(g.travel))
		if g.rapid.On {
			head += fmt.Sprintf("  RT %.2f/%.2f", mm(g.rapid.Press), mm(g.rapid.Release))
		}
		text := strings.Join(names, " ")
		if len(names) > 12 {
			text = fmt.Sprintf("%d Tasten", len(names))
		}
		id := fmt.Sprint("group:", n)
		first := swatch(depthColor(g.travel), 2) + plain.Render(head)
		if w > 40 {
			out = append(out, s.zones.mark(id, pad(first, 34)+dim.Render(ansi.Truncate(text, w-34, "…"))))
			continue
		}
		out = append(out, s.zones.mark(id, pad(first, w)), s.zones.mark(id, pad("   "+dim.Render(text), w)))
	}
	return out
}

func (s screen) viewMap() (string, string) {
	if s.kb == nil {
		return s.missing(s.kerr)
	}
	k := s.cursor()
	color := func(k keyboard.Key) keyboard.RGB {
		if s.remapped(k, s.layer) {
			return s.accent
		}
		return keyboard.RGB{48, 51, 60}
	}
	value := func(k keyboard.Key) (string, bool) {
		if !s.remapped(k, s.layer) {
			return "", false
		}
		return short(s.kb.Keymap[s.layer][k.Slot()]), false
	}
	layer, reset := "Hauptebene", "wieder "+factory(k).String()
	if s.layer == 1 {
		layer, reset = "mit Fn gedrückt", "Fn-Funktion entfernen"
	}
	controls := strings.Join([]string{
		s.row(0, "Ebene", s.arrows(0, layer)),
		s.row(1, "Taste "+k.Label, s.arrows(1, s.kb.Keymap[s.layer][k.Slot()].String())),
		s.row(2, "Zurücksetzen", dim.Render("  "+reset)),
		"",
		"  " + swatch(s.accent, 2) + dim.Render(" eigene Funktion    ") + dim.Render("Normal: ") + plain.Render(s.kb.Keymap[0][k.Slot()].String()) +
			dim.Render("   mit Fn: ") + plain.Render(s.kb.Keymap[1][k.Slot()].String()),
	}, "\n")
	return s.under(s.drawKeyboard(color, value, s.tall()), controls,
		"Pfeile bewegen · Enter belegen · e Ebene · Entf zurücksetzen · u zurück")
}

// ---- Maus

func (s screen) viewMouse() (string, string) {
	if s.ms == nil {
		return s.missing(s.merr)
	}
	if s.modal() {
		return s.under("", "", "")
	}
	st := s.ms.set
	sleep := fmt.Sprintf("%d s", st.Sleep())
	if st.Sleep() >= 60 {
		sleep = fmt.Sprintf("%d min", st.Sleep()/60)
	}
	left := []string{
		s.acc.Bold(true).Render("SENSOR UND FUNK"), "",
		s.row(0, "Abtastrate", s.arrows(0, fmt.Sprintf("%d Hz", st.Rate()))),
		s.row(1, "Lift-off", s.arrows(1, fmt.Sprintf("%.1f mm", st.LiftOff()))),
		s.row(2, "Entprellzeit", s.arrows(2, fmt.Sprintf("%d ms", st.Debounce()))),
		s.row(3, "Motion Sync", s.toggle(st.MotionSync())),
		s.row(4, "Ripple-Filter", s.toggle(st.Ripple())),
		s.row(5, "Linienkorr.", s.toggle(st.LineFix())),
		s.row(6, "Schlaf nach", s.arrows(6, sleep)),
		s.row(7, "DPI-Stufen", s.arrows(7, fmt.Sprint(st.Stages()))),
		"",
	}
	for _, l := range strings.Split(ansi.Wordwrap(mouseHints[min(s.Model.row, len(mouseHints)-1)], 34, " "), "\n") {
		left = append(left, dim.Render(l))
	}
	left = append(left, "", dim.Render("Firmware "+s.ms.info.Version))
	right := []string{s.acc.Bold(true).Render("DPI-STUFEN")}
	for i := range st.Stages() {
		x, y := st.StageDPI(i)
		v := fmt.Sprintf("%5d", x)
		if x != y {
			v += fmt.Sprintf(" (Y %d)", y)
		}
		if i == st.Active() {
			v += good.Render("  ● aktiv")
		}
		right = append(right, s.row(stageRow+i, fmt.Sprintf("Stufe %d", i+1), plain.Render(v)))
	}
	right = append(right, "", s.acc.Bold(true).Render("TASTEN"))
	for b := 1; b < mouse.Buttons; b++ {
		r := stageRow + st.Stages() + b - 1
		right = append(right, s.row(r, mouse.ButtonNames[b], s.arrows(r, st.Button(b))))
	}
	return beside(strings.Join(left, "\n"), s.W/2, strings.Join(right, "\n")),
		"↑↓ wählen · ←→ ändern · Enter eingeben · Leer Stufe aktivieren · u zurück"
}

var mouseHints = []string{
	"Höher reagiert feiner, braucht aber mehr Akku und CPU.",
	"Ab dieser Höhe hört die Maus beim Anheben auf zu zeigen.",
	"Verhindert Doppelklicks durch Prellen. Kleiner ist schneller.",
	"Gleicht Sensor und Funk an: gleichmäßiger, minimal später.",
	"Glättet Zittern bei hoher DPI, minimal später.",
	"Zieht fast gerade Linien gerade. Zum Zielen besser aus.",
	"Früher schlafen spart Akku.",
	"So viele Stufen schaltet die DPI-Taste durch.",
	"Die linke Maustaste bleibt immer Linksklick.",
}

// ---- Extras

func (s screen) viewExtras() (string, string) {
	if s.kb == nil {
		return s.missing(s.kerr)
	}
	if s.modal() {
		return s.under("", "", "")
	}
	e := s.kb.Extra
	if s.kb.ace {
		rows := []string{
			s.acc.Bold(true).Render("ACE 68 GT"), "",
			s.row(0, "SOCD A + D", s.toggle(s.socdOn())),
			s.row(1, "Win-Sperre", s.toggle(e.WinLock())),
			s.row(2, "Abtastrate", s.arrows(2, fmt.Sprintf("%d Hz", e.Rate))),
			"",
		}
		hint := []string{
			"Was gilt, wenn A und D zugleich gedrückt sind. In CS2 auf offiziellen Servern verboten: s schaltet es in jedem Bereich sofort aus und wieder ein. Welche Taste gewinnt, stellst du in der MCHOSE-Software ein.",
			"Sperrt die Win-Taste. Achtung: Alle Hyprland-Kürzel mit Super gehen dann nicht.",
			"Höher reagiert schneller, braucht aber mehr CPU.",
		}[min(s.Model.row, 2)]
		for l := range strings.SplitSeq(ansi.Wordwrap(hint, s.W-4, " "), "\n") {
			rows = append(rows, "  "+dim.Render(l))
		}
		return strings.Join(rows, "\n"), "↑↓ wählen · ←→ ändern · Enter umschalten · u zurücknehmen"
	}
	rows := []string{
		s.acc.Bold(true).Render("GANZE TASTATUR"), "",
		s.row(0, "SOCD A + D", s.arrows(0, socdModes[s.socdIndex()].name)),
		s.row(1, "Win-Sperre", s.toggle(e.WinLock())),
		s.row(2, "Totzone oben", s.arrows(2, fmt.Sprintf("%.2f mm", mm(e.DeadTop)))),
		s.row(3, "Totzone unten", s.arrows(3, fmt.Sprintf("%.2f mm", mm(e.DeadBottom)))),
		s.row(4, "Abtastrate", s.arrows(4, fmt.Sprintf("%d Hz", e.Rate))),
		"",
	}
	hint := []string{
		"Was gilt, wenn A und D zugleich gedrückt sind. In CS2 auf offiziellen Servern verboten: s schaltet es in jedem Bereich sofort aus und wieder ein. Solange es an ist, sperrt die Tastatur Auslösepunkt und Rapid Trigger von A und D.",
		"Sperrt die Win-Taste. Achtung: Alle Hyprland-Kürzel mit Super gehen dann nicht.",
		"Weg ganz oben, der ignoriert wird. Mehr schützt vor versehentlichem Auslösen.",
		"Weg ganz unten, der ignoriert wird. Mehr verhindert Aussetzer bei festem Druck.",
		"Beim Ändern startet die Tastatur neu und ist kurz weg.",
	}[min(s.Model.row, 4)]
	for l := range strings.SplitSeq(ansi.Wordwrap(hint, s.W-4, " "), "\n") {
		rows = append(rows, "  "+dim.Render(l))
	}
	rows = append(rows, "", "  "+dim.Render("Firmware "+s.kb.version))
	return strings.Join(rows, "\n"), "↑↓ wählen · ←→ ändern · Enter umschalten · u zurücknehmen"
}

// ---- Presets

func (s screen) viewPresets() (string, string) {
	at := min(s.Model.row, len(preset.All)-1)
	p := preset.All[at]
	top := ""
	if s.H >= 27 && (s.kb != nil || s.mc.HasBoard) {
		var now kbState // die Ace hat dieselben Tasten
		if s.kb != nil {
			now = *s.kb
		}
		look := p.Keyboard(now.State, now.limits, preset.Light)
		view := s
		view.kb = &kbState{State: look}
		view.picker = nil
		top = view.drawKeyboard(view.keyColor, nil, false) + "\n\n"
	}
	var left []string
	for i, x := range preset.All {
		n := "  " + plain.Render(x.Name)
		if i == at {
			n = s.acc.Render("▌ ") + strong.Render(x.Name)
		}
		left = append(left, s.zones.mark(fmt.Sprint("row:", i), pad(n, 24)))
	}
	w := s.W - 26
	var right []string
	add := func(st lipgloss.Style, text, indent string) {
		for i, l := range strings.Split(ansi.Wordwrap(text, w-4-len(indent), " "), "\n") {
			if i > 0 {
				l = indent + l
			}
			right = append(right, st.Render(l))
		}
	}
	add(plain, p.Desc, "")
	right = append(right, "")
	names := [6]string{"Licht", "Tasten", "Maus", "DPI", "Win-Sperre", "SOCD"}
	for i, d := range p.Details() {
		on := s.parts&preset.Part(1<<i) != 0
		box, st := faint.Render("○"), dim
		if on {
			box, st = s.acc.Render("●"), plain
		}
		head := box + " " + s.acc.Render(string("ltmdwo"[i])) + " " + st.Render(pad(names[i], 11))
		for l := range strings.SplitSeq(ansi.Wordwrap(d, w-4-15, " "), "\n") {
			right = append(right, s.zones.mark(fmt.Sprint("part:", i), pad(head+dim.Render(l), w-4)))
			head = strings.Repeat(" ", 15)
		}
	}
	if len(top) == 0 && len(right) < s.H-6 {
		right = append(right, "")
		add(dim, "DPI bleibt normalerweise gleich, damit dein Zielgefühl stimmt. Die Win-Sperre blockiert auch Hyprland-Kürzel.", "")
	}
	return top + beside(strings.Join(left, "\n"), 26, s.box(p.Name, right, w)),
		"↑↓ wählen · Enter anwenden · l/t/m/d/w/o Teil an/aus · u zurücknehmen"
}

// ---- Profile

func (s screen) viewProfiles() (string, string) {
	if s.modal() {
		return s.under("", "", "")
	}
	help := "Enter laden · + speichern · n umbenennen · x löschen"
	entry := func(i int, text string) string {
		n := "  " + plain.Render(text)
		if i == s.Model.row {
			n = s.acc.Render("▌ ") + strong.Render(text)
		}
		return s.zones.mark(fmt.Sprint("row:", i), pad(n, 44))
	}
	lines := []string{s.acc.Bold(true).Render("EIGENE PROFILE"), "", entry(0, "+ Aktuellen Stand speichern"), ""}
	if len(s.profiles) == 0 {
		lines = append(lines, "  "+dim.Render("Noch keine Profile. Ein Profil merkt sich alles von Tastatur und Maus."))
	}
	from, to := window(len(s.profiles), max(s.Model.row-1, 0), s.H-4)
	for i := from; i < to; i++ {
		lines = append(lines, entry(i+1, s.profiles[i]))
	}
	return strings.Join(lines, "\n"), help
}

// ---- Fenster

func (s screen) viewModal(room int) (string, string) {
	w := min(s.W, keysW)
	button := func(id, text string) string {
		return s.zones.mark(id, lipgloss.NewStyle().Foreground(lipgloss.Color("#101014")).Background(lipgloss.Color(s.accent.String())).Render(" "+text+" "))
	}
	cancel := s.zones.mark("cancel", dim.Render("[ Abbrechen ]"))
	switch {
	case s.confirm != nil:
		return s.box("Sicher?", []string{plain.Render(s.confirm.text), "", button("yes", "Ja") + "  " + cancel}, w), "j ja · Esc abbrechen"
	case s.input != nil:
		return s.box(s.input.prompt, []string{s.acc.Render("› ") + strong.Render(s.input.value) + s.acc.Render("█"), "", button("ok", "OK") + "  " + cancel}, w),
			"Enter übernehmen · Esc abbrechen"
	case s.list != nil:
		items := s.list.shown()
		find := s.acc.Render("Suche ") + dim.Render("einfach tippen")
		if s.list.filter != "" {
			find = s.acc.Render("Suche ") + strong.Render(s.list.filter) + s.acc.Render("█") + dim.Render(fmt.Sprintf("  %d Treffer", len(items)))
		}
		lines := []string{find}
		if len(s.list.cats) > 0 {
			var c []string
			for i, x := range s.list.cats {
				st := dim
				if i == s.list.cat && s.list.filter == "" {
					st = s.acc.Bold(true).Underline(true)
				}
				c = append(c, s.zones.mark(fmt.Sprint("cat:", i), st.Render(x.name)))
			}
			lines = append(lines, strings.Join(c, " "))
		}
		from, to := window(len(items), s.list.at, max(min(room-2-len(lines), 16), 3))
		for i := from; i < to; i++ {
			n := "  " + plain.Render(items[i])
			if i == s.list.at {
				n = s.acc.Render("▌ ") + strong.Render(items[i])
			}
			lines = append(lines, s.zones.mark(fmt.Sprint("item:", i), pad(n, w-4)))
		}
		return s.box(s.list.title, lines, w), map[bool]string{true: "↑↓ wählen · ←→ Gruppe · Enter übernehmen · Esc abbrechen", false: "↑↓ wählen · Enter übernehmen · Esc abbrechen"}[len(s.list.cats) > 0]
	}
	p := s.picker
	hex := p.c.String()
	if p.hex != "" && len(p.hex) < 6 {
		hex = "#" + p.hex + "█"
	}
	const bw = 40
	slide := func(i int, name string, v float64, at func(float64) keyboard.RGB) string {
		var b strings.Builder
		for x := range bw {
			f := float64(x) / (bw - 1)
			c := at(f)
			ch := " "
			if x == int(v*(bw-1)+0.5) {
				ch = "┃"
			}
			b.WriteString(lipgloss.NewStyle().Background(lipgloss.Color(c.String())).Foreground(lipgloss.Color(ink(c))).Render(ch))
		}
		st, mark := dim, "  "
		if p.row == i {
			st, mark = strong, s.acc.Render("▌ ")
		}
		return mark + st.Render(pad(name, 11)) + s.zones.mark(fmt.Sprint("slide:", i), b.String())
	}
	var sw strings.Builder
	for i, c := range palette {
		text := "   "
		if c == p.c {
			text = " ● "
		}
		sw.WriteString(s.zones.mark(fmt.Sprint("swatch:", i), lipgloss.NewStyle().Background(lipgloss.Color(c.String())).Foreground(lipgloss.Color(ink(c))).Render(text)))
	}
	st, mark := dim, "  "
	if p.row == 3 {
		st, mark = strong, s.acc.Render("▌ ")
	}
	return s.box(p.title, []string{
		slide(0, "Farbton", p.h, func(f float64) keyboard.RGB { return hsv(f*0.999, 1, 1) }),
		slide(1, "Sättigung", p.s, func(f float64) keyboard.RGB { return hsv(p.h, f, max(p.v, 0.3)) }),
		slide(2, "Helligkeit", p.v, func(f float64) keyboard.RGB { return hsv(p.h, p.s, f) }),
		mark + st.Render(pad("Palette", 11)) + sw.String(),
		"  " + swatch(p.c, 9) + "  " + strong.Render(pad(hex, 9)) + "  " + button("ok", "Übernehmen") + "  " + cancel,
	}, w), "↑↓ Regler · ←→ schieben · Shift grob · 0-9a-f Hex tippen · Enter übernehmen"
}

func (s screen) viewHelp() string {
	k := func(keys, what string) string { return "  " + s.acc.Render(pad(keys, 16)) + plain.Render(what) }
	h := func(t string) string { return strong.Render(t) }
	return strings.Join([]string{
		h("ÜBERALL"),
		k("s", "SOCD für A + D sofort aus oder wieder ein, z. B. vor CS2"),
		k("Tab, 1–8 · Esc", "Bereich wechseln · zur Startseite"),
		k("u", "letzte Änderung zurücknehmen, auch mehrfach"),
		k("Maus", "Klick wählt und ändert, Rad blättert"),
		k("F5 · q", "Geräte neu lesen · beenden"),
		h("TASTEN AUSWÄHLEN"),
		k("Leer · Ziehen", "markieren, mit der Maus auch mehrere am Stück"),
		k("a · w · Esc", "alle · WASD · Auswahl leeren"),
		k("↓ · Enter", "von der Tastatur zu den Reglern, mit ↑ zurück"),
		h("KÜRZEL"),
		k("+ - · t · r", "Auslösepunkt ändern · eingeben · Rapid Trigger"),
		k("f", "Auswahl färben (Licht)"),
		k("e · b · Entf", "Ebene · belegen · zurücksetzen (Belegung)"),
		k("l t m d w o", "Teile eines Presets an oder aus"),
		k("Leer · Enter", "DPI-Stufe aktivieren · Wert eingeben (Maus)"),
		"",
		dim.Render("Änderungen gehen sofort an die Geräte und bleiben dort gespeichert."),
	}, "\n")
}
