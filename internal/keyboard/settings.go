package keyboard

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"time"
)

const (
	Rows   = 5
	Cols   = 15
	Layers = 4
	Slots  = Rows * Cols

	// EffectCustom zeigt die Farben der einzelnen Tasten.
	EffectCustom = 1

	cmdSetValue  = 0x03
	cmdSetKey    = 0x05
	cmdGetKeymap = 0x12

	subSetColors  = 0x42
	subGetColors  = 0x45
	subTravel     = 0x0d
	subRapid      = 0x0e
	subSaveColors = 0x12
	subLimits     = 0x24

	flashErase = 1
	flashWrite = 2
)

type Effect struct {
	ID           byte
	Name         string
	Color, Speed bool
}

// Effects sind die Effekte, die ATK HUB fuer Tastaturen dieser Bauart kennt.
var Effects = []Effect{
	{0, "Aus", false, false},
	{1, "Eigene Tastenfarben", false, false},
	{2, "Einfarbig", true, false},
	{3, "Fokus", true, false},
	{4, "Regenbogen senkrecht", true, false},
	{5, "Regenbogen waagerecht", true, false},
	{6, "Atmen", true, true},
	{7, "Flatterband", true, true},
	{8, "Laser", true, true},
	{9, "Windrad", true, true},
	{11, "Wirbel", true, true},
	{13, "Farbkreis", false, true},
	{14, "Farbstrom", false, true},
	{19, "Bunte Wirbel", false, true},
	{23, "Doppelwirbel", false, true},
	{25, "Weihnachten", false, true},
	{26, "Spektrum atmend", true, true},
	{28, "Spektrum schwebend", true, true},
	{30, "Digitaler Regen", false, false},
	{31, "Taste leuchtet auf", true, true},
	{36, "Kreuz", true, true},
	{39, "Fingertipp-Welle", true, true},
}

func EffectByID(id byte) Effect {
	for _, e := range Effects {
		if e.ID == id {
			return e
		}
	}
	return Effect{ID: id, Name: fmt.Sprintf("Unbekannt (%d)", id), Color: true, Speed: true}
}

func (l Light) WithEffect(id byte) Light    { l.raw[2] = id; return l }
func (l Light) WithSpeed(v byte) Light      { l.raw[4] = v; return l }
func (l Light) WithBrightness(v byte) Light { l.raw[8] = min(v, 100); return l }

// LightFromBytes baut einen Lichtzustand aus den 8 Nutzbytes einer Sicherung.
func LightFromBytes(b []byte) (Light, error) {
	var l Light
	if len(b) != 8 {
		return l, errors.New("Licht: 8 Byte erwartet")
	}
	copy(l.raw[2:10], b)
	return l, nil
}

// Bytes liefert die 8 Nutzbytes fuer eine Sicherung.
func (l Light) Bytes() []byte { return bytes.Clone(l.raw[2:10]) }

func (l Light) Equal(o Light) bool { return bytes.Equal(l.raw[2:10], o.raw[2:10]) }

type RGB [3]byte

func (c RGB) String() string { return fmt.Sprintf("#%02x%02x%02x", c[0], c[1], c[2]) }

// Colors sind die Farben der einzelnen Tasten, Index = Zeile*Cols+Spalte.
type Colors [Slots]RGB

func (k *Keyboard) Colors() (Colors, error) {
	var out Colors
	for row := range Rows {
		for col := 0; col < Cols; col += 8 {
			n := min(8, Cols-col)
			r, err := k.send([packetSize]byte{cmdGetLight, subGetColors, byte(row), byte(col), byte(n)})
			if err != nil {
				return out, err
			}
			for i := range n {
				out[row*Cols+col+i] = RGB(r[5+3*i : 8+3*i])
			}
		}
	}
	return out, nil
}

// Plaetze ohne LED: die Tastatur meldet dort immer Schwarz.
var noLED = []int{2*Cols + 11, 3*Cols + 12, 4*Cols + 8}

// near: die Tastatur rundet Farben intern (an der RS6 Plus gemessen: bis 9
// je Kanal), exakter Vergleich waere falsch.
func near(a, b Colors) bool {
	const tolerance = 12
	for i := range a {
		for ch := range 3 {
			if d := int(a[i][ch]) - int(b[i][ch]); d > tolerance || d < -tolerance {
				return false
			}
		}
	}
	return true
}

// SetColors schreibt die geaenderten Bloecke, speichert und liest zurueck.
func (k *Keyboard) SetColors(c Colors) error {
	for _, i := range noLED {
		c[i] = RGB{}
	}
	old, err := k.Colors()
	if err != nil {
		return err
	}
	if old == c {
		return nil
	}
	for row := range Rows {
		for col := 0; col < Cols; col += 8 {
			n, at := min(8, Cols-col), row*Cols+col
			if [8]RGB(pad(c[at:at+n])) == [8]RGB(pad(old[at:at+n])) {
				continue
			}
			p := [packetSize]byte{cmdSetLight, subSetColors, byte(row), byte(col), byte(n)}
			for i := range n {
				copy(p[5+3*i:], c[at+i][:])
			}
			if _, err := k.send(p); err != nil {
				return err
			}
		}
	}
	k.pause(100 * time.Millisecond)
	if _, err := k.send([packetSize]byte{cmdSetValue, subCustom, subSaveColors}); err != nil {
		return err
	}
	got, err := k.Colors()
	if err != nil {
		return err
	}
	return same("Tastenfarben", near(got, c))
}

func pad(c []RGB) []RGB { return append(append([]RGB{}, c...), make([]RGB, 8-len(c))...) }

func same(what string, ok bool) error {
	if !ok {
		return fmt.Errorf("%s: Tastatur meldet andere Werte als gesendet", what)
	}
	return nil
}

// Travel sind die Ausloesepunkte in Tausendstel Millimeter.
type Travel [Slots]uint16

// Rapid ist die Rapid-Trigger-Einstellung einer Taste (Tausendstel mm).
type Rapid struct {
	On             bool
	Release, Press uint16
}

type Rapids [Slots]Rapid

// Limits sind die von der Tastatur gemeldeten Grenzen (Tausendstel mm).
type Limits struct{ TravelMax, TravelMin, TravelStep, RapidMax, RapidMin, RapidStep uint16 }

func (k *Keyboard) Limits() (Limits, error) {
	r, err := k.send([packetSize]byte{cmdGetValue, subCustom, subLimits})
	if err != nil {
		return Limits{}, err
	}
	u := func(i int) uint16 { return binary.BigEndian.Uint16(r[i:]) }
	return Limits{u(3), u(5), u(7), u(9), u(11), u(13)}, nil
}

// readBlock/writeBlock uebertragen Tabellen mit size Byte je Taste.
func (k *Keyboard) readBlock(sub byte, size, perPacket int) ([]byte, error) {
	var out []byte
	for at := 0; at < Slots; at += perPacket {
		n := min(perPacket, Slots-at)
		r, err := k.send([packetSize]byte{cmdGetValue, subCustom, sub, 0, 0, byte(at >> 8), byte(at), byte(n)})
		if err != nil {
			return nil, err
		}
		out = append(out, r[8:8+n*size]...)
	}
	return out, nil
}

func (k *Keyboard) writeBlock(sub byte, data []byte, size, perPacket int) error {
	for at := 0; at < Slots; at += perPacket {
		n := min(perPacket, Slots-at)
		p := [packetSize]byte{cmdSetValue, subCustom, sub, 0, 0, byte(at >> 8), byte(at), byte(n)}
		first, last := at == 0, at+perPacket >= Slots
		if first {
			p[8] = flashErase
		}
		if last {
			p[8] = flashWrite
		}
		copy(p[9:], data[at*size:(at+n)*size])
		if _, err := k.send(p); err != nil {
			return err
		}
		if first || last {
			k.pause(200 * time.Millisecond)
		}
	}
	got, err := k.readBlock(sub, size, perPacket)
	if err != nil {
		return err
	}
	return same("Auslösewerte", bytes.Equal(got, data))
}

func (k *Keyboard) Travel() (Travel, error) {
	var t Travel
	b, err := k.readBlock(subTravel, 2, 11)
	if err != nil {
		return t, err
	}
	for i := range t {
		t[i] = binary.BigEndian.Uint16(b[2*i:])
	}
	return t, nil
}

// SetTravel schreibt die ganze Tabelle, wenn sich etwas geaendert hat.
func (k *Keyboard) SetTravel(t Travel) error {
	old, err := k.Travel()
	if err != nil || old == t {
		return err
	}
	lim, err := k.Limits()
	if err != nil {
		return err
	}
	var b []byte
	for i, v := range t {
		if v != old[i] && (v < lim.TravelMin || v > lim.TravelMax) {
			return fmt.Errorf("Auslösepunkt %.2f mm außerhalb %.2f–%.2f mm", mm(v), mm(lim.TravelMin), mm(lim.TravelMax))
		}
		b = binary.BigEndian.AppendUint16(b, v)
	}
	return k.writeBlock(subTravel, b, 2, 11)
}

func mm(v uint16) float64 { return float64(v) / 1000 }

func (k *Keyboard) Rapid() (Rapids, error) {
	var t Rapids
	b, err := k.readBlock(subRapid, 5, 4)
	if err != nil {
		return t, err
	}
	for i := range t {
		e := b[5*i:]
		t[i] = Rapid{e[0] != 0, binary.BigEndian.Uint16(e[1:]), binary.BigEndian.Uint16(e[3:])}
	}
	return t, nil
}

func (k *Keyboard) SetRapid(t Rapids) error {
	old, err := k.Rapid()
	if err != nil || old == t {
		return err
	}
	lim, err := k.Limits()
	if err != nil {
		return err
	}
	var b []byte
	for i, v := range t {
		if v != old[i] && (min(v.Release, v.Press) < lim.RapidMin || max(v.Release, v.Press) > lim.RapidMax) {
			return fmt.Errorf("Rapid Trigger außerhalb %.2f–%.2f mm", mm(lim.RapidMin), mm(lim.RapidMax))
		}
		on := byte(0)
		if v.On {
			on = 1
		}
		b = append(b, on)
		b = binary.BigEndian.AppendUint16(b, v.Release)
		b = binary.BigEndian.AppendUint16(b, v.Press)
	}
	return k.writeBlock(subRapid, b, 5, 4)
}

// Action ist die Belegung einer Taste: Klasse und Kennung.
type Action [2]byte

// Keymap: Ebene, dann Zeile*Cols+Spalte.
type Keymap [Layers][Slots]Action

func (k *Keyboard) Keymap() (Keymap, error) {
	var m Keymap
	const total, chunk = Layers * Slots * 2, 28
	var b []byte
	for at := 0; at < total; at += chunk {
		n := min(chunk, total-at)
		r, err := k.send([packetSize]byte{cmdGetKeymap, byte(at >> 8), byte(at), byte(n)})
		if err != nil {
			return m, err
		}
		b = append(b, r[4:4+n]...)
	}
	for i := range Layers * Slots {
		m[i/Slots][i%Slots] = Action(b[2*i : 2*i+2])
	}
	return m, nil
}

// SetKeymap schreibt nur die geaenderten Tasten.
func (k *Keyboard) SetKeymap(m Keymap) error {
	old, err := k.Keymap()
	if err != nil || old == m {
		return err
	}
	for l := range Layers {
		for i, a := range m[l] {
			if a == old[l][i] {
				continue
			}
			if _, err := k.send([packetSize]byte{cmdSetKey, byte(l), byte(i / Cols), byte(i % Cols), a[0], a[1]}); err != nil {
				return err
			}
		}
	}
	got, err := k.Keymap()
	if err != nil {
		return err
	}
	return same("Tastenbelegung", got == m)
}
