package mouse

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"time"
)

const (
	cmdWrite = 0x07
	cmdRead  = 0x08

	addrSystem = 0x0000 // Abtastrate, Stufenzahl, aktive Stufe
	addrLOD    = 0x000a
	addrDPI    = 0x000c
	addrKeys   = 0x0060
	addrAdv    = 0x00a9

	MaxStages = 8
	MinDPI    = 10
	MaxDPI    = 42000
)

var Rates = []int{125, 250, 500, 1000, 2000, 4000, 8000}
var rateCodes = map[int]byte{125: 8, 250: 4, 500: 2, 1000: 1, 2000: 0x10, 4000: 0x20, 8000: 0x40}

// Settings enthaelt die Rohbytes der Bereiche, die das Tool aendern kann.
type Settings struct {
	System [10]byte
	LOD    [2]byte
	DPI    [MaxStages * 4]byte
	Keys   [Buttons * 4]byte
	Adv    [10]byte // Entprellen, Motion Sync, Schlaf, Linie, Ripple als Paare
}

func (s Settings) Rate() int {
	for hz, c := range rateCodes {
		if c == s.System[0] {
			return hz
		}
	}
	return 0
}
func (s Settings) Stages() int      { return int(s.System[2]) }
func (s Settings) Active() int      { return int(s.System[4]) }
func (s Settings) LiftOff() float64 { return float64(s.LOD[0]+6) / 10 }
func (s Settings) StageDPI(i int) (x, y int) {
	r := s.DPI[4*i:]
	return decodeDPI(r[0], r[2]&15), decodeDPI(r[1], r[2]>>4)
}

func pair(b []byte, v byte) { b[0], b[1] = v, 0x55-v }

func (s Settings) WithRate(hz int) (Settings, error) {
	c, ok := rateCodes[hz]
	if !ok {
		return s, fmt.Errorf("Abtastrate %d Hz gibt es nicht (%v)", hz, Rates)
	}
	pair(s.System[0:], c)
	return s, nil
}

func (s Settings) WithActive(i int) (Settings, error) {
	if i < 0 || i >= s.Stages() {
		return s, fmt.Errorf("DPI-Stufe %d gibt es nicht (1–%d)", i+1, s.Stages())
	}
	pair(s.System[4:], byte(i))
	return s, nil
}

func (s Settings) WithStages(n int) (Settings, error) {
	if n < 1 || n > MaxStages {
		return s, fmt.Errorf("1 bis %d DPI-Stufen möglich", MaxStages)
	}
	for i := s.Stages(); i < n; i++ { // neue Stufen brauchen gueltige Werte
		if checksum(s.DPI[4*i:4*i+4]) != 0 {
			s, _ = s.WithDPI(i, 1600)
		}
	}
	pair(s.System[2:], byte(n))
	if s.Active() >= n {
		pair(s.System[4:], byte(n-1))
	}
	return s, nil
}

// WithLiftOff nimmt Millimeter, 0,7 bis 1,7.
func (s Settings) WithLiftOff(mm float64) (Settings, error) {
	c := int(mm*10+0.5) - 6
	if c < 1 || c > 11 {
		return s, fmt.Errorf("Lift-off %.1f mm außerhalb 0,7–1,7 mm", mm)
	}
	pair(s.LOD[:], byte(c))
	return s, nil
}

// QuantizeDPI rundet auf den naechsten Wert, den der Sensor kennt.
func QuantizeDPI(d int) int {
	step := 10
	if d > 30000 {
		step = 100
	} else if d > 10000 {
		step = 50
	}
	return min(max((d+step/2)/step*step, MinDPI), MaxDPI)
}

func (s Settings) WithDPI(i, dpi int) (Settings, error) {
	if i < 0 || i >= MaxStages {
		return s, fmt.Errorf("DPI-Stufe %d gibt es nicht", i+1)
	}
	if dpi < MinDPI || dpi > MaxDPI {
		return s, fmt.Errorf("DPI %d außerhalb %d–%d", dpi, MinDPI, MaxDPI)
	}
	b, n := encodeDPI(QuantizeDPI(dpi))
	r := s.DPI[4*i : 4*i+4]
	r[0], r[1], r[2] = b, b, n<<4|n
	r[3] = checksum(r[:3])
	return s, nil
}

// Kodierung des Sensors PAW3950Ultra: 10er-Schritte bis 10000, dann 50er,
// ueber 30000 verdoppelt.
func encodeDPI(d int) (b, nibble byte) {
	if d > 30000 {
		nibble, d = 1, d/2
	}
	code := d/10 - 1
	if d > 10000 {
		code = (d - 10050) / 50
		nibble |= 2
	}
	return byte(code), nibble | byte(code>>8&3)<<2
}

func decodeDPI(b, nibble byte) int {
	code := int(b) | int(nibble>>2&3)<<8
	d := (code + 1) * 10
	if nibble&2 != 0 {
		d = 10050 + code*50
	}
	if nibble&1 != 0 {
		d *= 2
	}
	return d
}

func (m *Mouse) memory(cmd byte, addr int, data []byte) ([]byte, error) {
	f := [17]byte{0: reportID, 1: cmd, 5: byte(len(data))}
	binary.BigEndian.PutUint16(f[3:], uint16(addr))
	if cmd == cmdWrite {
		copy(f[6:16], data)
	}
	f[16] = checksum(f[:16])
	r, err := m.port.Exchange(f[:], time.Second, func(b []byte) bool {
		return len(b) >= 17 && b[0] == reportID && b[1] == cmd && bytes.Equal(b[3:5], f[3:5])
	})
	if err != nil {
		return nil, err
	}
	if r[2] != 0 {
		return nil, fmt.Errorf("Maus lehnt Zugriff auf %#04x ab (Status %d)", addr, r[2])
	}
	return r[6 : 6+len(data)], nil
}

func (m *Mouse) region(cmd byte, addr int, b []byte) error {
	for at := 0; at < len(b); at += 8 {
		part := b[at:min(at+8, len(b))]
		if len(b) == 10 { // 10-Byte-Zeilen immer am Stueck
			part = b
		}
		r, err := m.memory(cmd, addr+at, part)
		if err != nil {
			return err
		}
		if cmd == cmdRead {
			copy(part, r)
		}
		if len(b) == 10 {
			break
		}
	}
	return nil
}

func (m *Mouse) Settings() (Settings, error) {
	var s Settings
	on, err := m.query(cmdOnline)
	if err != nil {
		return s, err
	}
	if on[0] == 0 {
		return s, ErrAsleep
	}
	for _, r := range []struct {
		a int
		b []byte
	}{{addrSystem, s.System[:]}, {addrLOD, s.LOD[:]}, {addrDPI, s.DPI[:]}, {addrKeys, s.Keys[:]}, {addrAdv, s.Adv[:]}} {
		if err := m.region(cmdRead, r.a, r.b); err != nil {
			return s, err
		}
	}
	return s, nil
}

func (s Settings) validate() error {
	for i := 0; i < len(s.System); i += 2 {
		if checksum(s.System[i:i+2]) != 0 {
			return fmt.Errorf("Mausdaten beschädigt (Systemzeile)")
		}
		if checksum(s.Adv[i:i+2]) != 0 {
			return fmt.Errorf("Mausdaten beschädigt (Erweitert)")
		}
	}
	for i := range Buttons {
		if checksum(s.Keys[4*i:4*i+4]) != 0 {
			return fmt.Errorf("Mausdaten beschädigt (Taste %d)", i+1)
		}
	}
	if checksum(s.LOD[:]) != 0 || s.Rate() == 0 || s.Stages() < 1 || s.Stages() > MaxStages || s.Active() >= s.Stages() {
		return fmt.Errorf("Mausdaten beschädigt")
	}
	for i := range s.Stages() {
		if checksum(s.DPI[4*i:4*i+4]) != 0 {
			return fmt.Errorf("Mausdaten beschädigt (DPI-Stufe %d)", i+1)
		}
	}
	return nil
}

// SetSettings schreibt nur geaenderte Bereiche und liest zurueck.
func (m *Mouse) SetSettings(s Settings) error {
	if err := s.validate(); err != nil {
		return err
	}
	old, err := m.Settings()
	if err != nil || old == s {
		return err
	}
	if old.DPI != s.DPI {
		if err := m.region(cmdWrite, addrDPI, s.DPI[:]); err != nil {
			return err
		}
	}
	if old.LOD != s.LOD {
		if err := m.region(cmdWrite, addrLOD, s.LOD[:]); err != nil {
			return err
		}
	}
	if old.Keys != s.Keys {
		if s.Button(0) != "Linksklick" {
			return fmt.Errorf("die linke Maustaste bleibt Linksklick")
		}
		if err := m.region(cmdWrite, addrKeys, s.Keys[:]); err != nil {
			return err
		}
	}
	if old.Adv != s.Adv {
		if err := m.region(cmdWrite, addrAdv, s.Adv[:]); err != nil {
			return err
		}
	}
	if old.System != s.System {
		if err := m.region(cmdWrite, addrSystem, s.System[:]); err != nil {
			return err
		}
	}
	got, err := m.Settings()
	if err != nil {
		return err
	}
	if got != s {
		return fmt.Errorf("Maus meldet andere Werte als gesendet")
	}
	return nil
}
