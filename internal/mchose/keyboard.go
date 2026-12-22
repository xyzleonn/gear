package mchose

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"time"

	"gear/internal/hidraw"
	"gear/internal/keyboard"
)

const (
	aceVendor, aceProduct = 0x3837, 0x3007

	chunk       = 56
	cmdProfile  = 0x04
	cmdSettings = 0x05
	cmdKeys     = 0xa0
	cmdMap      = 0x08 // Belegung
	cmdPairs    = 0xa4 // was SOCD-Tasten senden
	cmdColors   = 0x0a
	slots       = 128
	layers      = 4
)

// EffectCustom zeigt die Farben der einzelnen Tasten.
const EffectCustom = 0

// Usage Page 1, Usage 0
var aceMarker = []byte{0x05, 0x01, 0x09, 0x00, 0xa1, 0x01}

// Effects: 23 fehlt, gear kann ihn nicht einstellen.
var Effects = []struct {
	ID    byte
	Name  string
	Color bool
}{
	{EffectCustom, "Eigene Tastenfarben", false},
	{3, "Dauerhaft", true}, {4, "Atmen", true}, {1, "Farbkreis", false}, {2, "Farbverlauf", true},
	{5, "Disco", false}, {6, "Welle quer", true}, {7, "Welle hoch", true}, {8, "Aus der Mitte", true},
	{9, "Sternenlicht", true}, {10, "Wirbel", true}, {11, "Auf und ab", true}, {12, "Abprallen", true},
	{13, "Ringe beim Tippen", true}, {14, "Ringe auf Licht", true}, {15, "Nachleuchten", true},
	{16, "Tasten-Feuerwerk", true}, {17, "Lichtsäulen", true}, {18, "Schräger Strom", true},
	{19, "Laserregen", true}, {20, "Lichtpunkte", true}, {21, "Feuerwerk", true}, {22, "Dreiecke", true},
}

// BoardRates: 16000 und 32000 Hz brauchen USB 3 und bleiben weg.
var BoardRates = []int{1000, 2000, 4000, 8000}
var boardRate = map[byte]int{4: 1000, 3: 2000, 2: 4000, 1: 8000, 0: 16000, 5: 32000}

// Keys: Tastenplaetze der Ace 68 GT, spaltenweise.
var Keys = func() []int {
	var out []int
	for i := range 79 {
		if !slices.Contains([]int{9, 16, 19, 29, 39, 49, 59, 61, 69, 73, 75}, i) {
			out = append(out, i)
		}
	}
	return out
}()

// order sind dieselben Plaetze in der Reihenfolge von keyboard.Layout, aus der
// am Geraet gelesenen Belegung. Beide Tastaturen haben dieselben 68 Tasten.
var order = [][]int{
	{0, 10, 20, 30, 40, 50, 60, 70, 1, 11, 21, 31, 41, 51, 63},
	{2, 12, 22, 32, 42, 52, 62, 72, 3, 13, 23, 33, 43, 53, 71},
	{4, 14, 24, 34, 44, 54, 64, 74, 5, 15, 25, 35, 45, 55},
	{6, 26, 36, 46, 56, 66, 76, 7, 17, 27, 37, 47, 57, 65},
	{8, 18, 28, 38, 48, 58, 68, 78, 67, 77},
}

// Slot ist der Platz der Taste auf der Ace 68 GT.
func Slot(k keyboard.Key) (int, bool) {
	i := slices.Index(keyboard.Layout[k.Row], k)
	if i < 0 || i >= len(order[k.Row]) {
		return 0, false
	}
	return order[k.Row][i], true
}

var WASD = []int{order[1][2], order[2][1], order[2][2], order[2][3]}

const (
	MinPoint, MaxPoint = 10, 330 // Hundertstel Millimeter
	MinRapid, MaxRapid = 2, 330
)

// Board ist der Stand des aktiven Speicherplatzes.
type Board struct {
	Profile byte
	Set     [64]byte
	Keys    [slots * 8]byte
	Map     [layers][slots * 3]byte
	Pairs   [pairCount * 6]byte
	Colors  [slots * 3]byte
}

func (b Board) Effect() byte        { return b.Set[8] }
func (b Board) Brightness() int     { return int(b.Set[9]) }
func (b Board) Speed() int          { return 4 - int(min(b.Set[10], 4)) }
func (b Board) Color() keyboard.RGB { return keyboard.RGB(b.Set[14:17]) }
func (b Board) Rate() int           { return boardRate[b.Set[4]&15] }

func (b Board) EffectName() string {
	for _, e := range Effects {
		if e.ID == b.Effect() {
			return e.Name
		}
	}
	return fmt.Sprintf("Effekt %d", b.Effect())
}

func (b Board) WithEffect(id byte) Board       { b.Set[8] = id; return b }
func (b Board) WithBrightness(v int) Board     { b.Set[9] = byte(min(max(v, 0), 100)); return b }
func (b Board) WithSpeed(v int) Board          { b.Set[10] = byte(4 - min(max(v, 0), 4)); return b }
func (b Board) WithColor(c keyboard.RGB) Board { copy(b.Set[14:17], c[:]); b.Set[12] = 0; return b }
func (b Board) WithRate(hz int) (Board, error) {
	if !slices.Contains(BoardRates, hz) {
		return b, fmt.Errorf("Abtastrate %d Hz gibt es nicht (%v)", hz, BoardRates)
	}
	for code, v := range boardRate {
		if v == hz {
			b.Set[4] = b.Set[4]&0xf0 | code
		}
	}
	return b, nil
}

// Aufbau je Taste (8 Byte): 0 Schalter, 1 Modus, 2 und Bit 0 von 3 der
// Ausloesepunkt minus 1, Bits 1 bis 4 von 3 die Genauigkeit von Rapid
// Trigger, 4/5 druecken und 6/7 loslassen, jeweils mit Totzone ab Bit 1.
func (b Board) key(slot int) []byte { return b.Keys[8*slot : 8*slot+8] }

// Point ist der Ausloesepunkt in Hundertsteln.
func (b Board) Point(slot int) int {
	k := b.key(slot)
	return (int(k[2]) | int(k[3]&1)<<8) + 1
}
func (b Board) RapidOn(slot int) bool { return b.key(slot)[1]&15 != 0 }

// Rapid ist der Weg fuer Rapid Trigger beim Druecken in Hundertsteln.
func (b Board) Rapid(slot int) float64 { return b.path(slot, 4) }

// RapidUp ist der Weg beim Loslassen.
func (b Board) RapidUp(slot int) float64 { return b.path(slot, 6) }

func (b Board) path(slot, i int) float64 {
	k := b.key(slot)
	v := float64((int(k[i]) | int(k[i+1]&1)<<8) + 1)
	switch k[3] >> 3 & 3 {
	case 1: // Schritte von 0,005 mm
		v /= 2
	case 2: // 0,001 mm
		v /= 10
	}
	return v
}

func (b Board) WithPoint(at []int, v int) (Board, error) {
	if v < MinPoint || v > MaxPoint {
		return b, fmt.Errorf("Auslösepunkt %.2f mm außerhalb %.2f–%.2f mm", float64(v)/100, MinPoint/100., MaxPoint/100.)
	}
	for _, s := range at {
		b.Keys[8*s+2] = byte(v - 1)
		b.Keys[8*s+3] = b.Keys[8*s+3]&^1 | byte((v-1)>>8)
	}
	return b, nil
}

func (b Board) WithRapidOn(at []int, on bool) Board {
	for _, s := range at {
		if on == b.RapidOn(s) {
			continue
		}
		b.Keys[8*s+1] &= 0xf0
		if on {
			b.Keys[8*s+1] |= 1
		}
	}
	return b
}

// WithRapid stellt Druecken und Loslassen gleich ein.
func (b Board) WithRapid(at []int, v int) (Board, error) { return b.withRapidPaths(at, v, v) }

func (b Board) withRapidPaths(at []int, press, release int) (Board, error) {
	for _, v := range []int{press, release} {
		if v < MinRapid || v > MaxRapid {
			return b, fmt.Errorf("Rapid Trigger %.2f mm außerhalb %.2f–%.2f mm", float64(v)/100, MinRapid/100., MaxRapid/100.)
		}
	}
	for _, s := range at {
		b.Keys[8*s+3] &= 1
		for i, v := range map[int]int{4: press, 6: release} {
			b.Keys[8*s+i] = byte(v - 1)
			b.Keys[8*s+i+1] = b.Keys[8*s+i+1]&^1 | byte((v-1)>>8)
		}
	}
	return b, nil
}

type exchanger interface {
	Exchange(out []byte, wait time.Duration, match func([]byte) bool) ([]byte, error)
	Close() error
}

type boardPort struct{ port exchanger }

func (p boardPort) send(cmd byte, off, n int, data []byte) ([]byte, error) {
	f := make([]byte, 65) // 0: keine Report-ID
	f[1], f[2], f[5], f[6], f[7] = 0x55, cmd, byte(n), byte(off), byte(off>>8)
	copy(f[9:], data)
	for _, x := range f[5:] {
		f[4] += x
	}
	// Ist nebenher die MCHOSE-Software offen, laesst die Tastatur Befehle
	// fallen. Alle hier duerfen doppelt ankommen, also nochmal fragen.
	var r []byte
	var err error
	for range 5 {
		r, err = p.port.Exchange(f, 300*time.Millisecond, func(b []byte) bool {
			return len(b) >= 64 && b[0] == 0xaa && b[1] == cmd && b[5] == f[6] && b[6] == f[7] && b[4] <= f[5]
		})
		if !errors.Is(err, hidraw.ErrTimeout) {
			break
		}
	}
	if err != nil {
		return nil, err
	}
	return r[8 : 8+min(int(r[4]), chunk)], nil
}

func (p boardPort) readBlock(cmd byte, off int, b []byte) error {
	for at := 0; at < len(b); at += chunk {
		n := min(chunk, len(b)-at)
		r, err := p.send(cmd, off+at, n, nil)
		if err != nil {
			return err
		}
		if len(r) != n {
			return errors.New("Antwort ist zu kurz")
		}
		copy(b[at:], r)
	}
	return nil
}

// writeBlock schickt nur Abschnitte mit Aenderungen, immer volle 56 Byte.
func (p boardPort) writeBlock(cmd byte, off int, now, old []byte, step int) error {
	for at := 0; at < len(now); at++ {
		if now[at] == old[at] {
			continue
		}
		from := min(at/step*step, len(now)-chunk)
		if _, err := p.send(cmd+1, off+from, chunk, now[from:from+chunk]); err != nil {
			return err
		}
		at = from + chunk - 1
	}
	return nil
}

func (p boardPort) read() (Board, error) {
	var b Board
	r, err := p.send(cmdProfile, 0, chunk, nil)
	if err != nil {
		return b, err
	}
	if len(r) < 2 || r[1] < 1 || r[0] >= r[1] || r[0] > 3 {
		return b, errors.New("Speicherplatz unklar")
	}
	b.Profile = r[0]
	if err := p.readBlock(cmdSettings, 64*int(b.Profile), b.Set[:]); err != nil {
		return b, err
	}
	if b.Set[2] != 0xaa || b.Set[3] != 0xbb {
		return b, errors.New("Einstellungen haben einen unbekannten Aufbau")
	}
	if err := p.readBlock(cmdKeys, slots*8*int(b.Profile), b.Keys[:]); err != nil {
		return b, err
	}
	for _, s := range Keys {
		if b.Keys[8*s]>>4 != 0xa {
			return b, errors.New("Tasten haben einen unbekannten Aufbau")
		}
	}
	for l := range b.Map {
		if err := p.readBlock(cmdMap, mapAt(b.Profile, l), b.Map[l][:]); err != nil {
			return b, err
		}
	}
	if err := p.readBlock(cmdPairs, 256*int(b.Profile), b.Pairs[:]); err != nil {
		return b, err
	}
	return b, p.readBlock(cmdColors, 512*int(b.Profile), b.Colors[:])
}

func mapAt(profile byte, layer int) int { return 512 * (layers*int(profile) + layer) }

// merge uebernimmt nach dst, was want gegenueber base aendert.
func merge(dst, want, base []byte) {
	for i := range want {
		if want[i] != base[i] {
			dst[i] = want[i]
		}
	}
}

func (p boardPort) write(want, base Board) error {
	now, err := p.read()
	if err != nil {
		return err
	}
	if now.Profile != base.Profile {
		return errors.New("die Tastatur steht inzwischen auf einem anderen Speicherplatz, nichts geschrieben")
	}
	next := now
	merge(next.Set[:], want.Set[:], base.Set[:])
	merge(next.Keys[:], want.Keys[:], base.Keys[:])
	merge(next.Colors[:], want.Colors[:], base.Colors[:])
	if want.Map != base.Map || want.Pairs != base.Pairs {
		if now.Map != base.Map || now.Pairs != base.Pairs {
			return errors.New("die Belegung wurde inzwischen woanders geändert, nichts geschrieben")
		}
		next.Map, next.Pairs = want.Map, want.Pairs
	}
	// Farben vor dem Effekt, der sie zeigt
	if err := p.writeBlock(cmdColors, 512*int(now.Profile), next.Colors[:], now.Colors[:], 3); err != nil {
		return err
	}
	if err := p.writeBlock(cmdSettings, 64*int(now.Profile), next.Set[:], now.Set[:], 1); err != nil {
		return err
	}
	if err := p.writeBlock(cmdKeys, slots*8*int(now.Profile), next.Keys[:], now.Keys[:], 8); err != nil {
		return err
	}
	// Erst neue Paare, dann die Belegung, dann alte Paare leeren: so zeigt nie
	// eine Taste auf einen leeren Eintrag.
	both := now.Pairs
	for i := 0; i < len(both); i += 6 {
		if e := next.Pairs[i : i+6]; !bytes.Equal(e, make([]byte, 6)) {
			copy(both[i:], e)
		}
	}
	at := 256 * int(now.Profile)
	if err := p.writeBlock(cmdPairs, at, both[:], now.Pairs[:], 6); err != nil {
		return err
	}
	for l := range next.Map {
		if err := p.writeBlock(cmdMap, mapAt(now.Profile, l), next.Map[l][:], now.Map[l][:], 3); err != nil {
			return err
		}
	}
	if err := p.writeBlock(cmdPairs, at, next.Pairs[:], both[:], 6); err != nil {
		return err
	}
	got, err := p.read()
	if err != nil {
		return err
	}
	if got != next {
		return errors.New("die Tastatur meldet andere Werte als gesendet")
	}
	return nil
}

func openBoard() (boardPort, error) {
	path, err := hidraw.Find(aceVendor, aceProduct, aceMarker)
	if err != nil {
		return boardPort{}, err
	}
	p, err := hidraw.Open(path)
	return boardPort{p}, err
}
