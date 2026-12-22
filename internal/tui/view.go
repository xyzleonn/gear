package tui

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"atk/internal/keyboard"
	"atk/internal/mouse"
	"atk/internal/preset"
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
	case !keyboard.EffectByID(e).Color:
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
	v.WindowTitle = "ATK"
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
	name := s.acc.Bold(true).Render("ATK")
	dev := s.devices()
	fill := s.W - ansi.StringWidth(name) - ansi.StringWidth(dev) - 3
	b.WriteString(edge("╭─ ") + name + " " + edge(strings.Repeat("─", max(fill, 0))) + " " + dev + edge(" ╮") + "\n")

	var body, help string
	if s.help {
		body, help = s.viewHelp(), "beliebige Taste schließt"
	} else {
		body, help = s.body()
	}
	lines := []string{s.tabBar(), ""}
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
	case s.busy || s.dirtyKb || s.dirtyMs:
		mark, st = "… ", s.acc
	}
	status := ansi.Truncate(strings.ReplaceAll(s.status, "\n", "; "), s.W-14, "…")
	hint := s.zones.mark("help", dim.Render("? Hilfe"))
	fill = s.W - ansi.StringWidth(mark+status) - 10
	b.WriteString(edge("╰─ ") + st.Render(mark+status) + " " + edge(strings.Repeat("─", max(fill, 0))) + " " + hint + edge(" ╯"))
	return b.String()
}

func (s screen) devices() string {
	dot := func(on bool) string {
		if on {
			return good.Render("●")
		}
		return alarm.Render("○")
	}
	out := dot(s.kb != nil) + plain.Render(" RS6 Plus") + faint.Render("  ·  ") + dot(s.ms != nil) + plain.Render(" "+s.mouseName())
	if s.ms != nil {
		in := s.ms.info
		st := good
		if in.Battery <= 20 {
			st = alarm
		}
		n := min(max((in.Battery+10)/20, 0), 5)
		out += " " + st.Render(strings.Repeat("━", n)) + faint.Render(strings.Repeat("━", 5-n)) + dim.Render(fmt.Sprintf(" %d%%", in.Battery))
		if in.Charging {
			out += good.Render(" lädt")
		}
	}
	return out
}

func (s screen) mouseName() string {
	if s.ms == nil || s.ms.info.CID == 2 && s.ms.info.MID == 44 {
		return "Fierce X"
	}
	return "Maus"
}

func (s screen) tabBar() string {
	var b strings.Builder
	for i, t := range tabs {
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
	switch s.tab {
	case tabLight:
		return s.viewLight()
	case tabKeys:
		return s.viewKeys()
	case tabMouse:
		return s.viewMouse()
	case tabExtras:
		return s.viewExtras()
	case tabPresets:
		return s.viewPresets()
	}
	return s.viewProfiles()
}

// ---- Bausteine

func (s screen) row(i int, name, value string) string {
	mark, st := "  ", dim
	if i == s.Model.row && !s.modal() {
		mark, st = s.acc.Render("▌ "), strong
	}
	return s.zones.mark(fmt.Sprint("row:", i), mark+st.Render(pad(name, 14))) + value
}

func (s screen) arrows(i int, value string) string {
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
		return s.acc.Render("━━●") + plain.Render(" an")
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
	return "\n  " + alarm.Render(err.Error()), "F5 neu lesen · q beenden"
}

// ---- Tastatur

// keyColor ist die Farbe einer Taste in der Vorschau.
func (s screen) keyColor(k keyboard.Key) keyboard.RGB {
	if s.picker != nil && s.picker.live {
		return s.picker.c
	}
	l := s.kb.Light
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

// drawKeyboard zeichnet Tasten mit dunkler Unterkante. value fuellt die
// zweite Zeile, nil laesst sie leer.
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
				if r == s.kr && i == s.kc {
					face = lipgloss.NewStyle().Background(lipgloss.Color("#ffffff")).Foreground(lipgloss.Color("#101014")).Bold(true)
					foot = face
				}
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
	e := keyboard.EffectByID(l.Effect())
	note := func(used bool) string {
		if used {
			return ""
		}
		return dim.Render("  wirkt hier nicht")
	}
	c := keyboard.RGB(l.Color())
	theme := "eigene Farben"
	if s.theme >= 0 {
		theme = preset.Themes[s.theme].Name
	}
	controls := strings.Join([]string{
		s.row(0, "Effekt", s.arrows(0, e.Name)),
		s.row(1, "Farbe", swatch(c, 6)+plain.Render(" "+c.String())+note(e.Color)),
		s.row(2, "Helligkeit", s.bar(2, int(l.Brightness()), 100, 30, false)),
		s.row(3, "Tempo", s.bar(3, int(l.Speed()), 255, 30, !e.Speed)+note(e.Speed)),
		s.row(4, "Farbthema", s.arrows(4, theme)),
	}, "\n")
	help := "↑↓ wählen · ←→ ändern · Enter Auswahl öffnen · u zurücknehmen · Tab weiter"
	body, help := s.under(s.drawKeyboard(s.keyColor, nil, s.tall()), controls, help)
	if s.W < keysW+36 {
		return body, help
	}
	var items []string
	at := slices.IndexFunc(keyboard.Effects, func(x keyboard.Effect) bool { return x.ID == l.Effect() })
	from, to := window(len(keyboard.Effects), at, s.H-3)
	for i := from; i < to; i++ {
		n := "  " + dim.Render(keyboard.Effects[i].Name)
		if i == at {
			n = s.acc.Render("▌ ") + strong.Render(keyboard.Effects[i].Name)
		}
		items = append(items, s.zones.mark(fmt.Sprint("effect:", i), pad(n, 28)))
	}
	return beside(body, keysW+4, s.box("Effekte", items, 32)), help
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

func (s screen) viewKeys() (string, string) {
	if s.kb == nil {
		return s.missing(s.kerr)
	}
	k := s.cursor()
	i := k.Slot()
	n := 0
	for _, v := range s.picked {
		if v {
			n++
		}
	}
	value := func(k keyboard.Key) (string, bool) {
		j := k.Slot()
		if s.picked[j] {
			return "●", false
		}
		if s.layer == 1 {
			return short(s.kb.Keymap[1][j]), false
		}
		return fmt.Sprintf("%.1f", mm(s.kb.Travel[j])), s.kb.Rapid[j].On
	}
	rt := s.kb.Rapid[i]
	rapid := dim.Render("aus")
	if rt.On {
		rapid = s.acc.Render("an") + plain.Render(fmt.Sprintf("  drücken %.2f / loslassen %.2f mm", mm(rt.Press), mm(rt.Release)))
	}
	chosen := dim.Render("  gilt für diese Taste")
	if n > 0 {
		chosen = s.acc.Render(fmt.Sprintf("  gilt für %d markierte", n))
	}
	layer := "Haupt"
	if s.layer == 1 {
		layer = "Fn"
	}
	if p, ok := s.kb.Pairs.Find(i); ok {
		other := p.A()
		if other == i {
			other = p.B()
		}
		name := "?"
		for _, k := range keyboard.Layout[other/keyboard.Cols] {
			if k.Slot() == other {
				name = k.Label
			}
		}
		rapid = s.acc.Render(p.Name()+" mit "+name) + dim.Render("  Wege gesperrt, siehe Extras")
	}
	label := func(t string) string { return dim.Render(pad(t, 15)) }
	info := strings.Join([]string{
		strong.Render(pad(k.Label, 7)) + dim.Render("Ebene ") + s.acc.Render(layer) + chosen,
		label("Auslösepunkt") + plain.Render(fmt.Sprintf("%.2f mm", mm(s.kb.Travel[i]))),
		label("Rapid Trigger") + rapid,
		label("Belegung") + plain.Render(s.kb.Keymap[0][i].String()) + dim.Render("   mit Fn: ") + plain.Render(s.kb.Keymap[1][i].String()),
		label("Farbe") + swatch(s.kb.Colors[i], 4) + plain.Render(" "+s.kb.Colors[i].String()) + dim.Render("   Zahl = mm, unterstrichen = Rapid Trigger"),
	}, "\n")
	static := func(k keyboard.Key) keyboard.RGB {
		if moving(s.kb.Light.Effect()) {
			return lit(scale(s.accent, 0.3), 100)
		}
		return s.keyColor(k)
	}
	return s.under(s.drawKeyboard(static, value, s.tall()), info,
		"Leer markieren · + tiefer · - höher · r RT · f Farbe · b Belegung · e Ebene")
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
		s.acc.Bold(true).Render("Sensor und Funk"), "",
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
	right := []string{s.acc.Bold(true).Render("DPI")}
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
	right = append(right, "", s.acc.Bold(true).Render("Tasten"))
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
	rows := []string{
		s.acc.Bold(true).Render("Ganze Tastatur"), "",
		s.row(0, "Win-Sperre", s.toggle(e.WinLock())),
		s.row(1, "Totzone oben", s.arrows(1, fmt.Sprintf("%.2f mm", mm(e.DeadTop)))),
		s.row(2, "Totzone unten", s.arrows(2, fmt.Sprintf("%.2f mm", mm(e.DeadBottom)))),
		s.row(3, "Abtastrate", s.arrows(3, fmt.Sprintf("%d Hz", e.Rate))),
		s.row(4, "SOCD A + D", s.arrows(4, socdModes[s.socdIndex()].name)),
		"",
	}
	hint := []string{
		"Sperrt die Win-Taste. Achtung: Alle Hyprland-Kürzel mit Super gehen dann nicht.",
		"Weg ganz oben, der ignoriert wird. Mehr schützt vor versehentlichem Auslösen.",
		"Weg ganz unten, der ignoriert wird. Mehr verhindert Aussetzer bei festem Druck.",
		"Beim Ändern startet die Tastatur neu und ist kurz weg.",
		"Was gilt, wenn A und D zugleich gedrückt sind. In CS2 auf offiziellen Servern verboten, dort ausschalten! Solange es an ist, sperrt die Tastatur Auslösepunkt und Rapid Trigger von A und D.",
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
	if s.H >= 27 && s.kb != nil {
		look := p.Keyboard(s.kb.State, s.kb.limits, preset.Light)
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
	names := [5]string{"Licht", "Tasten", "Maus", "DPI", "Win-Sperre"}
	for i, d := range p.Details() {
		on := s.parts&preset.Part(1<<i) != 0
		box, st := faint.Render("○"), dim
		if on {
			box, st = s.acc.Render("●"), plain
		}
		head := box + " " + s.acc.Render(string("ltmdw"[i])) + " " + st.Render(pad(names[i], 11))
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
		"↑↓ wählen · Enter anwenden · l/t/m/d/w Teil an/aus · u zurücknehmen"
}

// ---- Profile

func (s screen) viewProfiles() (string, string) {
	if s.modal() {
		return s.under("", "", "")
	}
	help := "Enter laden · s speichern · n umbenennen · x löschen"
	if len(s.profiles) == 0 {
		return "\n  " + plain.Render("Noch keine Profile.") + "\n\n  " +
			dim.Render("Ein Profil merkt sich alles von Tastatur und Maus."), "s aktuellen Stand speichern"
	}
	lines := []string{s.acc.Bold(true).Render("Eigene Profile"), ""}
	from, to := window(len(s.profiles), s.Model.row, s.H-2)
	for i := from; i < to; i++ {
		n := "  " + plain.Render(s.profiles[i])
		if i == s.Model.row {
			n = s.acc.Render("▌ ") + strong.Render(s.profiles[i])
		}
		lines = append(lines, s.zones.mark(fmt.Sprint("row:", i), pad(n, 44)))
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
		from, to := window(len(items), s.list.at, max(min(room-3, 16), 3))
		for i := from; i < to; i++ {
			n := "  " + plain.Render(items[i])
			if i == s.list.at {
				n = s.acc.Render("▌ ") + strong.Render(items[i])
			}
			lines = append(lines, s.zones.mark(fmt.Sprint("item:", i), pad(n, w-4)))
		}
		return s.box(s.list.title, lines, w), "↑↓ wählen · Enter übernehmen · Esc abbrechen"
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
		h("Überall"),
		k("Tab, 1–6", "Bereich wechseln"),
		k("u", "letzte Änderung zurücknehmen, auch mehrfach"),
		k("F5 · q", "Geräte neu lesen · beenden"),
		k("Maus", "Klick wählt und ändert, Rad blättert"),
		k("Shift + ←→", "größere Schritte"),
		h("Tasten"),
		k("Leer · a · w", "Taste markieren · alle/keine · WASD markieren"),
		k("+ - · t", "Auslösepunkt schrittweise · genau eingeben"),
		k("r · R", "Rapid Trigger an/aus · Wege eingeben"),
		k("f · b · e", "Farbe · Belegung · Haupt- und Fn-Ebene wechseln"),
		h("Maus"),
		k("Leer · Enter", "DPI-Stufe aktivieren · Wert eingeben"),
		h("Presets und Profile"),
		k("l t m d w", "Licht, Tasten, Maus, DPI, Win-Sperre ein-/ausschließen"),
		k("s · n · x", "Profil speichern · umbenennen · löschen"),
		"",
		dim.Render("Änderungen gehen sofort an die Geräte und bleiben dort gespeichert."),
		dim.Render("Bewegte Effekte zeigt die Vorschau nur angenähert."),
	}, "\n")
}
