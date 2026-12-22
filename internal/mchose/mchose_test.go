package mchose

import (
	"encoding/hex"
	"slices"
	"strings"
	"testing"
	"time"

	"gear/internal/hidraw"
	"gear/internal/keyboard"
)

func raw(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(strings.ReplaceAll(s, " ", ""))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// Am Geraet gelesen.
const (
	a7Config  = "00 30 20 00 20 03 20 03 e8 03 80 0c 00 19 10 a4 01 01 01 03 00 00 00 00 10 00 00 00 20 00 00 00 30 00 00 00 40 00 00 00 50 00 00 00 00 00 00 00 00 fc 80 20 03 20 03 e8 03 80 0c 00 19 10 a4"
	l7Config  = "00 31 21 01 90 01 b0 04 40 06 80 0c 00 19 90 65 06 01 02 05 00 00 00 00 10 00 00 00 20 00 00 00 30 00 00 00 40 00 00 00 50 00 00 00 00 00 00 00 00 fd 80 90 01 b0 04 40 06 80 0c 00 19 90 65"
	aceConfig = "5000aabb01000006036400000000f2e3ff0064ff050100000464000001ffffff64000032000f0001ffb28a101010101010101010101010101010101010101010"
)

type fakeMouse struct {
	pid    uint16
	mem    Config
	reply  []byte
	stale  bool // erste Antwort ist die des vorigen Befehls
	ignore bool // nimmt Schreiben nicht an
	writes int
	lose   int // so viele Lesebefehle gehen verloren
}

func (f *fakeMouse) Close() error { return nil }
func (f *fakeMouse) SetFeature(b []byte) error {
	if len(b) != map[byte]int{short: 21, long: 65}[b[0]] {
		panic("Laenge")
	}
	d := slices.Clone(b)
	for i := range d[1:] {
		d[i+1] ^= 0xff
	}
	if f.lose > 0 && d[1] != cmdWrite {
		f.lose--
		return nil
	}
	switch d[1] {
	case cmdStatus:
		copy(d[2:], []byte{0x37, 0x38, byte(f.pid), byte(f.pid >> 8), 5, 0x2c, 2, 4, 0, 93, 1})
	case cmdVersion:
		copy(d[2:], "\x085.44.2.4")
	case cmdRead:
		copy(d[2:], f.mem[:])
	case cmdWrite:
		f.writes++
		if !f.ignore {
			f.mem = Config(d[2:])
		}
	default:
		panic("unerwarteter Befehl")
	}
	f.stale = true
	f.reply = d
	return nil
}
func (f *fakeMouse) GetFeature(b []byte) error {
	if f.reply == nil {
		return nil
	}
	d := slices.Clone(f.reply)
	if f.stale {
		f.stale = false
		d[1] = 0x42
	}
	copy(b[1:], d[1:])
	for i := range b[1:] {
		b[i+1] ^= 0xff
	}
	return nil
}

func TestMouse(t *testing.T) {
	f := &fakeMouse{pid: 0x4019, mem: Config(raw(t, a7Config))}
	p := mousePort{f, 300 * time.Millisecond}
	m, err := p.read(true)
	if err != nil {
		t.Fatal(err)
	}
	if m.Name != "A7 V2 Ultra" || m.Version != "5.44.2.4" || m.Battery != 93 || !m.Charging || m.Rate() != 2000 || m.Set.DPI(m.Active()) != 800 {
		t.Fatalf("%+v", m)
	}
	n, err := m.WithDPI(0, 1610)
	if err != nil {
		t.Fatal(err)
	}
	if n, err = n.WithRate(1000); err != nil {
		t.Fatal(err)
	}
	if err := p.write(n.Set, m.Set); err != nil {
		t.Fatal(err)
	}
	want := m.Set
	want[atWired] = 0x20
	want[atX], want[atX+1], want[atY], want[atY+1] = 0x40, 6, 0x40, 6
	if f.mem != want {
		t.Errorf("% x\n% x", f.mem, want)
	}
	if _, err := m.WithActive(1); err == nil {
		t.Error("Stufe 2 von 1 angenommen")
	}
	if _, err := m.WithDPI(0, 42050); err == nil {
		t.Error("DPI zu hoch")
	}
}

func TestMouseLostReplies(t *testing.T) {
	f := &fakeMouse{pid: 0xb0, mem: Config(raw(t, l7Config)), lose: 2}
	p := mousePort{f, time.Second}
	m, err := p.read(false)
	if err != nil {
		t.Fatal(err)
	}
	n, _ := m.WithRate(8000)
	f.lose = 3
	if err := p.write(n.Set, m.Set); err != nil || f.mem != n.Set {
		t.Error(err)
	}
}

func TestMouseL7(t *testing.T) {
	m := Mouse{Wired: true, MaxDPI: 26000, Set: Config(raw(t, l7Config))}
	if m.Set.Stages() != 6 || m.Active() != 1 || m.Set.DPI(1) != 1200 || m.Set.DPI(5) != 26000 || m.Rate() != 2000 {
		t.Errorf("%+v", m)
	}
	m.Wired = false
	if m.Rate() != 1000 {
		t.Errorf("Funk: %d", m.Rate())
	}
}

func TestMouseRefusals(t *testing.T) {
	c := Config(raw(t, a7Config))
	f := &fakeMouse{pid: 0x4019, mem: c}
	p := mousePort{f, 150 * time.Millisecond}
	if err := p.write(Config{}, c); err == nil || f.writes != 0 {
		t.Error("leeren Block geschrieben")
	}
	n := c
	n[atWired] = 0x20
	f.mem[0] = 1 // Profil inzwischen gewechselt
	if err := p.write(n, c); err == nil || f.writes != 0 {
		t.Error("in fremdes Profil geschrieben")
	}
	f.mem, f.ignore = c, true
	if err := p.write(n, c); err == nil {
		t.Error("nicht bestaetigte Aenderung als Erfolg gemeldet")
	}
	f.pid = 0x1234
	if _, err := p.read(true); err == nil {
		t.Error("unbekanntes Modell angenommen")
	}
	f.pid = 0
	if _, err := p.read(false); err != ErrAsleep {
		t.Errorf("schlafende Maus: %v", err)
	}
}

type fakeBoard struct {
	mem     map[byte][]byte
	profile byte
	writes  []byte
	calls   int
	lose    int // jeder wievielte Befehl verloren geht, 0: keiner
}

func (f *fakeBoard) Close() error { return nil }
func (f *fakeBoard) Exchange(out []byte, _ time.Duration, match func([]byte) bool) ([]byte, error) {
	if len(out) != 65 || out[0] != 0 || out[1] != 0x55 {
		panic("Rahmen")
	}
	f.calls++
	if f.lose > 0 && f.calls%f.lose == 0 {
		return nil, hidraw.ErrTimeout
	}
	r := slices.Clone(out[1:])
	var sum byte
	for _, x := range r[4:] {
		sum += x
	}
	if sum != r[3] {
		panic("Pruefsumme")
	}
	r[0] = 0xaa
	off, n := int(r[5])|int(r[6])<<8, int(r[4])
	switch cmd := r[1]; cmd {
	case cmdProfile:
		copy(r[8:], []byte{f.profile, 3})
	case cmdSettings, cmdKeys, cmdMap, cmdPairs, cmdColors:
		copy(r[8:8+n], f.mem[cmd][off:])
	case cmdSettings + 1, cmdKeys + 1, cmdMap + 1, cmdPairs + 1, cmdColors + 1:
		f.writes = append(f.writes, cmd)
		if n != 56 {
			panic("Schreiben immer 56 Byte")
		}
		copy(f.mem[cmd-1][off:off+n], r[8:])
	default:
		panic("unerwarteter Befehl")
	}
	if !match(r) {
		return nil, hidraw.ErrTimeout
	}
	return r, nil
}

func ace(t *testing.T) *fakeBoard {
	f := &fakeBoard{mem: map[byte][]byte{cmdSettings: make([]byte, 192), cmdKeys: make([]byte, 3072),
		cmdMap: make([]byte, 6144), cmdPairs: make([]byte, 768), cmdColors: make([]byte, 1536)}, profile: 1}
	copy(f.mem[cmdSettings][64:], raw(t, aceConfig))
	for i := range slots {
		k := "a00095001d1e1d1e"
		if slices.Contains(Keys, i) {
			k = "a00195001d1e1d1e"
		}
		if i == 14 {
			k = "a1029514091e091e" // Genauigkeit 0,001 mm
		}
		copy(f.mem[cmdKeys][1024+8*i:], raw(t, k))
	}
	copy(f.mem[cmdMap][2048+3*14:], []byte{16, 0, 4})
	copy(f.mem[cmdMap][2048+3*34:], []byte{16, 0, 7})
	return f
}

func TestBoardSOCD(t *testing.T) {
	f := ace(t)
	p := boardPort{f}
	// Eintrag 0 gehoert einer anderen Sondertaste (MT auf Ebene 1)
	copy(f.mem[cmdMap][2048+512+3*50:], []byte{typeMT, 0, 0})
	copy(f.mem[cmdPairs][256:], []byte{16, 0, 9, 16, 1, 0})
	old, err := p.read()
	if err != nil {
		t.Fatal(err)
	}
	before := slices.Clone(f.mem[cmdMap])
	on, err := old.WithSOCD(true)
	if err != nil || !on.SOCD() || old.SOCD() {
		t.Fatal(err)
	}
	if err := p.write(on, old); err != nil {
		t.Fatal(err)
	}
	m := f.mem[cmdMap][2048:]
	if !slices.Equal(m[42:45], []byte{148, 1, 34}) || !slices.Equal(m[102:105], []byte{148, 2, 14}) ||
		!slices.Equal(f.mem[cmdPairs][256:274], []byte{16, 0, 9, 16, 1, 0, 16, 0, 4, 16, 0, 7, 16, 0, 7, 16, 0, 4}) {
		t.Errorf("% x\n% x", m[42:105], f.mem[cmdPairs][256:274])
	}
	off, err := on.WithSOCD(false)
	if err != nil || off != old {
		t.Fatal("Ausschalten stellt nicht den alten Stand her", err)
	}
	f.writes = nil
	if err := p.write(off, on); err != nil || !slices.Equal(before, f.mem[cmdMap]) {
		t.Error("nicht zurückgeschrieben", err)
	}
	if f.writes[0] != cmdMap+1 { // sonst zeigt A kurz auf einen leeren Eintrag
		t.Errorf("Reihenfolge % x", f.writes)
	}
	// inzwischen in der MCHOSE-Software geaendert
	f.mem[cmdMap][2048] = 99
	if err := p.write(on, old); err == nil {
		t.Error("fremde Änderung überschrieben")
	}
	x := old
	x.Map[0][3*slotA+2] = 5 // A sendet B
	if n, err := x.WithSOCD(true); err == nil || n != x {
		t.Error("andere Belegung überschrieben")
	}
	bad := on
	bad.Pairs = [pairCount * 6]byte{}
	if n, err := bad.WithSOCD(false); err == nil || n != bad {
		t.Error("A ohne Buchstaben gelassen")
	}
}

// So hat die MCHOSE-Software SOCD am Geraet gespeichert.
func TestBoardSOCDFromSoftware(t *testing.T) {
	var b Board
	copy(b.Map[0][42:], []byte{0x94, 0, 0x22})
	copy(b.Map[0][102:], []byte{0x94, 1, 0x0e})
	copy(b.Pairs[:], []byte{0x10, 0, 4, 0x10, 0, 7, 0x10, 0, 7, 0x10, 0, 4})
	off, err := b.WithSOCD(false)
	if err != nil || off.SOCD() || *off.action(14) != plainA || *off.action(34) != plainD || off.Pairs != (Board{}).Pairs {
		t.Fatal(err)
	}
	if on, err := off.WithSOCD(true); err != nil || on != b {
		t.Error("gear speichert SOCD anders als die Software", err)
	}
}

func TestBoardLostReplies(t *testing.T) {
	f := ace(t)
	f.lose = 3
	p := boardPort{f}
	b, err := p.read()
	if err != nil {
		t.Fatal(err)
	}
	n, _ := b.WithSOCD(true)
	if err := p.write(n, b); err != nil {
		t.Error(err)
	}
	f.lose = 1
	if _, err := p.read(); err == nil {
		t.Error("stumme Tastatur nicht gemeldet")
	}
}

func TestBoardWinLockAndColors(t *testing.T) {
	f := ace(t)
	p := boardPort{f}
	b, _ := p.read()
	n := b.WithWinLock(true).WithKeyColor(38, keyboard.RGB{1, 2, 3}).WithEffect(EffectCustom)
	if err := p.write(n, b); err != nil {
		t.Fatal(err)
	}
	g, _ := p.read()
	if !g.WinLock() || g.WithWinLock(false).Set[6] != b.Set[6] || g.KeyColor(85) != (keyboard.RGB{1, 2, 3}) || g.EffectName() != "Eigene Tastenfarben" {
		t.Error("falsch geschrieben")
	}
	for i, x := range f.mem[cmdColors] {
		if x != 0 && i < 512 {
			t.Fatal("anderer Speicherplatz gefärbt")
		}
	}
}

func TestBoard(t *testing.T) {
	f := ace(t)
	p := boardPort{f}
	b, err := p.read()
	if err != nil {
		t.Fatal(err)
	}
	if b.EffectName() != "Dauerhaft" || b.Color().String() != "#f2e3ff" || b.Brightness() != 100 || b.Rate() != 8000 || b.Speed() != 4 {
		t.Errorf("%s %s %d %d", b.EffectName(), b.Color(), b.Brightness(), b.Rate())
	}
	if len(Keys) != 68 || b.Point(22) != 150 || b.Rapid(22) != 30 || b.Rapid(14) != 1 || !b.RapidOn(14) || b.RapidOn(9) {
		t.Errorf("%d Tasten, %d, %v, %v", len(Keys), b.Point(22), b.Rapid(22), b.Rapid(14))
	}
	other := slices.Clone(f.mem[cmdKeys][:1024])
	n := b.WithColor(keyboard.RGB{1, 2, 3}).WithBrightness(40)
	n, _ = n.WithPoint(Keys, 300)
	n, _ = n.WithRapid(WASD, 10)
	n = n.WithRapidOn([]int{0, 14}, false)
	if err := p.write(n, b); err != nil {
		t.Fatal(err)
	}
	g, _ := p.read()
	if g != n || g.Point(77) != 300 || g.Point(9) != 150 || g.Rapid(14) != 10 || g.Rapid(0) != 30 || g.RapidOn(0) {
		t.Error("falsch geschrieben")
	}
	if k := g.key(22); k[5] != 0x1e || k[7] != 0x1e { // Totzone bleibt
		t.Errorf("% x", k)
	}
	if !slices.Equal(other, f.mem[cmdKeys][:1024]) {
		t.Error("anderer Speicherplatz veraendert")
	}
	f.writes = nil
	if err := p.write(g, g); err != nil || len(f.writes) != 0 {
		t.Error("ohne Aenderung geschrieben")
	}
	if err := p.write(g.WithBrightness(41), g); err != nil || len(f.writes) != 1 {
		t.Errorf("%d Schreibvorgaenge fuer die Helligkeit: %v", len(f.writes), err)
	}
	f.profile = 0
	if err := p.write(g.WithBrightness(1), g); err == nil {
		t.Error("in fremden Speicherplatz geschrieben")
	}
	if _, err := b.WithPoint(Keys, 331); err == nil {
		t.Error("Auslösepunkt zu tief")
	}
	if _, err := b.WithRate(16000); err == nil {
		t.Error("16 kHz angenommen")
	}
}

func TestSlotsCoverEveryKey(t *testing.T) {
	var got []int
	for _, row := range keyboard.Layout {
		for _, k := range row {
			s, ok := Slot(k)
			if !ok {
				t.Errorf("%s hat keinen Platz", k.Label)
			}
			got = append(got, s)
		}
	}
	slices.Sort(got)
	if !slices.Equal(got, Keys) {
		t.Errorf("%v\n%v", got, Keys)
	}
	if !slices.Equal(WASD, []int{22, 14, 24, 34}) { // so auch in der Rohsicherung
		t.Error("WASD", WASD)
	}
}
