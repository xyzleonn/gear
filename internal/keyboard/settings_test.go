package keyboard

import (
	"bytes"
	"testing"
	"time"
)

// dev bildet die Tabellen der Tastatur nach.
type dev struct {
	fake
	colors  Colors
	travel  [2 * Slots]byte
	rapid   [5 * Slots]byte
	keymap  [Layers * Slots * 2]byte
	saved   bool
	flashes []byte
	extra   map[byte][]byte
	pair    []byte // Eintrag 0 ab Byte 7
}

func (d *dev) Exchange(out []byte, w time.Duration, match func([]byte) bool) ([]byte, error) {
	p := out[1:]
	r := make([]byte, 384)
	copy(r, p)
	table := func(sub byte) ([]byte, int) {
		if sub == subTravel {
			return d.travel[:], 2
		}
		return d.rapid[:], 5
	}
	switch {
	case p[0] == cmdGetLight && p[1] == subGetColors:
		for i := range int(p[4]) {
			copy(r[5+3*i:], d.colors[int(p[2])*Cols+int(p[3])+i][:])
		}
	case p[0] == cmdSetLight && p[1] == subSetColors:
		for i := range int(p[4]) {
			at := int(p[2])*Cols + int(p[3]) + i
			c := RGB(p[5+3*i : 8+3*i])
			if at == 2*Cols+11 || at == 3*Cols+12 || at == 4*Cols+8 {
				c = RGB{} // keine LED
			} else if !d.ignore {
				c[0] = byte(min(int(c[0])+6, 255)) // Rundung der Tastatur
			}
			if !d.ignore {
				d.colors[at] = c
			}
		}
	case p[0] == cmdSetValue && p[2] == subSaveColors:
		d.saved = true
	case p[0] == cmdGetValue && p[2] == subPair:
		copy(r[7:], []byte{0, 0xff, 5, 0xdc, 1, 0, 0xff, 0xff, 0xff, 0xff})
		if p[6] == 0 && d.pair != nil {
			copy(r[7:], d.pair)
		}
	case p[0] == cmdGetValue && d.extra[p[2]] != nil:
		copy(r[3:], d.extra[p[2]])
	case p[0] == cmdSetValue && (d.extra[p[2]] != nil || p[2] == subRestart):
		d.extra[p[2]] = bytes.Clone(p[3:8])
	case p[0] == cmdGetValue && p[2] == subLimits:
		copy(r[3:], []byte{0x0e, 0x10, 0, 100, 0, 10, 0x09, 0xc4, 0, 10, 0, 10})
	case p[0] == cmdGetValue && (p[2] == subTravel || p[2] == subRapid):
		t, n := table(p[2])
		copy(r[8:], t[int(p[6])*n:(int(p[6])+int(p[7]))*n])
	case p[0] == cmdSetValue && (p[2] == subTravel || p[2] == subRapid):
		t, n := table(p[2])
		d.flashes = append(d.flashes, p[8])
		copy(t[int(p[6])*n:(int(p[6])+int(p[7]))*n], p[9:])
	case p[0] == cmdGetKeymap:
		at := int(p[1])<<8 | int(p[2])
		copy(r[4:], d.keymap[at:at+int(p[3])])
	case p[0] == cmdSetKey:
		at := 2 * (int(p[1])*Slots + int(p[2])*Cols + int(p[3]))
		copy(d.keymap[at:], p[4:6])
	default:
		return d.fake.Exchange(out, w, match)
	}
	if !match(r) {
		panic("Antwort passt nicht")
	}
	return r, nil
}

func newDev() (*dev, *Keyboard) {
	d := &dev{fake: *newFake(), extra: map[byte][]byte{
		subFeature: {0, 0, 0, 0, 1}, subDeadZone: {0, 160, 0, 160, 0}, subReportRate: {0, 0, 0, 0, 0}}}
	for i := range Slots {
		copy(d.travel[2*i:], []byte{0x04, 0x4c})
		copy(d.rapid[5*i:], []byte{1, 4, 0x1a, 4, 0x1a})
	}
	return d, &Keyboard{d, func(time.Duration) {}}
}

func TestColorsRoundTrip(t *testing.T) {
	d, k := newDev()
	c, _ := k.Colors()
	c[0], c[Slots-1], c[2*Cols+14] = RGB{255, 0, 1}, RGB{2, 3, 4}, RGB{9, 9, 9}
	c[2*Cols+11] = RGB{200, 200, 200} // Platz ohne LED darf nicht stoeren
	if err := k.SetColors(c); err != nil || d.colors[0] != (RGB{255, 0, 1}) || !d.saved {
		t.Fatal(err, d.saved)
	}
	d.ignore = true
	c[5] = RGB{0, 255, 0}
	if k.SetColors(c) == nil {
		t.Fatal("ignorierte Farbe nicht erkannt")
	}
}

func TestTravelRoundTripFlashFlagsAndLimits(t *testing.T) {
	d, k := newDev()
	v, err := k.Travel()
	if err != nil || v[74] != 1100 {
		t.Fatal(v, err)
	}
	v[15], v[74] = 3300, 1500
	if err := k.SetTravel(v); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(d.flashes, []byte{1, 0, 0, 0, 0, 0, 2}) {
		t.Fatal(d.flashes)
	}
	v[3] = 9000
	if k.SetTravel(v) == nil {
		t.Fatal("zu tiefer Auslösepunkt angenommen")
	}
}

func TestRapidRoundTrip(t *testing.T) {
	_, k := newDev()
	v, _ := k.Rapid()
	v[7] = Rapid{false, 500, 600}
	v[74] = Rapid{true, 100, 200}
	if err := k.SetRapid(v); err != nil {
		t.Fatal(err)
	}
	if got, _ := k.Rapid(); got != v {
		t.Fatal(got)
	}
}

func TestKeymapWritesOnlyChanges(t *testing.T) {
	d, k := newDev()
	m, _ := k.Keymap()
	d.sent = nil
	m[3][74], _ = ParseAction("F5")
	if err := k.SetKeymap(m); err != nil {
		t.Fatal(err)
	}
	if d.keymap[len(d.keymap)-1] != 0x3e {
		t.Fatal("letzte Taste nicht gesetzt")
	}
}

func TestLayout(t *testing.T) {
	seen := map[int]bool{}
	for r, row := range Layout {
		w := 0
		for _, k := range row {
			w += k.Width
			if k.Col >= Cols || seen[k.Slot()] {
				t.Errorf("Taste %v doppelt oder außerhalb", k)
			}
			seen[k.Slot()] = true
		}
		if w != 64 || row[len(row)-1].Col != 14 {
			t.Errorf("Zeile %d: Breite %d, letzte Spalte %d", r, w, row[len(row)-1].Col)
		}
	}
	if len(seen) != 68 {
		t.Errorf("%d Tasten statt 68", len(seen))
	}
}

func TestExtraRoundTrip(t *testing.T) {
	d, k := newDev()
	e, err := k.Extra()
	if err != nil || e.Rate != 8000 || e.WinLock() || e.DeadTop != 160 {
		t.Fatal(e, err)
	}
	n := e.WithWinLock(true)
	n.DeadBottom = 200
	if again, err := k.SetExtra(n); err != nil || again {
		t.Fatal(again, err)
	}
	if !bytes.Equal(d.extra[subFeature], []byte{0, 0, 0, 1, 1}) || d.extra[subRestart] != nil {
		t.Fatal(d.extra)
	}
	n.Rate = 1000
	if again, err := k.SetExtra(n); err != nil || !again || d.extra[subReportRate][0] != 3 || d.extra[subRestart][0] != 1 {
		t.Fatal(again, err, d.extra)
	}
	n.Rate, n.DeadTop = 1000, 900
	if _, err := k.SetExtra(n); err == nil {
		t.Fatal("zu große Totzone angenommen")
	}
	n.DeadTop, n.Rate = 160, 1234
	if _, err := k.SetExtra(n); err == nil {
		t.Fatal("falsche Rate angenommen")
	}
}

// Bytes einer echten RS6 Plus mit SOCD auf A und D.
func TestPairedKeysAreNotWritten(t *testing.T) {
	d, k := newDev()
	d.pair = []byte{2, 0, 5, 0xe6, 0, 1, 2, 1, 2, 3}
	base, err := k.State()
	if err != nil {
		t.Fatal(err)
	}
	p, ok := base.Pairs.Find(33)
	if !ok || p.A != 31 || p.B != 33 || p.Name() != "SOCD" {
		t.Fatal(p, ok)
	}
	if _, ok := base.Pairs.Find(32); ok {
		t.Fatal("S ist nicht gepaart")
	}
	s := base
	s.Travel[31], s.Travel[32] = 2000, 2000
	if _, err := k.Apply(s, base); err != nil {
		t.Fatal(err)
	}
	if got, _ := k.Travel(); got[31] != base.Travel[31] || got[32] != 2000 {
		t.Fatal(got[31], got[32])
	}
}

func TestActionNamesParse(t *testing.T) {
	for _, n := range ActionNames() {
		if a, err := ParseAction(n); err != nil || a.String() != n {
			t.Errorf("%q -> %v %v", n, a, err)
		}
	}
}
