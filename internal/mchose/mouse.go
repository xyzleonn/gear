// Package mchose spricht mit den MCHOSE-Geraeten: Maeuse A7 V2 Ultra und
// L7 Pro, Tastatur Ace 68 GT.
package mchose

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
	"time"

	"gear/internal/hidraw"
)

const (
	short = 0x11 // Befehl und 19 Byte
	long  = 0x12 // Befehl und 63 Byte

	cmdVersion = 0x04
	cmdStatus  = 0x06
	cmdWrite   = 0x57
	cmdRead    = 0x67

	MaxStages = 6
	MinDPI    = 50
)

// Usage Page 0xFF01, Usage 1, Report-ID 0x11
var mouseMarker = []byte{0x06, 0x01, 0xff, 0x09, 0x01, 0xa1, 0x01, 0x85, short}

var mouseIDs = []struct {
	vendor, product uint16
	wired           bool
}{
	{0x3837, 0x4019, true}, {0x5253, 0x00b0, true},
	{0x3837, 0x100b, false}, {0x3837, 0x1020, false}, {0x3837, 0x1021, false},
	{0x5253, 0x100b, false}, {0x5253, 0x1020, false}, {0x5253, 0x1021, false},
}

type model struct {
	name   string
	maxDPI int
}

// models: Die Maus nennt ihre eigene Nummer auch hinter einem Empfaenger.
var models = map[uint16]model{0x4019: {"A7 V2 Ultra", 42000}, 0x00b0: {"L7 Pro", 26000}}

// ErrAsleep: der Empfaenger ist da, die Maus antwortet nicht.
var ErrAsleep = errors.New("Maus schläft oder ist aus, bitte kurz bewegen")

var Rates = []int{125, 500, 1000, 2000, 4000, 8000}

// Config ist der Einstellungsblock der Maus. Was hier nicht benannt ist
// (Tasten, Makros), geht unveraendert zurueck.
type Config [63]byte

const (
	atWired    = 1
	atWireless = 2
	atX        = 4
	atStages   = 16
	atY        = 51
)

func (c Config) valid() bool {
	n := c.Stages()
	d := c.DPI(0)
	return c[0] < 3 && n >= 1 && n <= MaxStages && d >= MinDPI && d <= 42000
}

func (c Config) Stages() int   { return int(c[atStages]) }
func (c Config) DPI(i int) int { return int(binary.LittleEndian.Uint16(c[atX+2*i:])) }

// Mouse ist der gelesene Stand einer Maus.
type Mouse struct {
	Path     string
	Name     string
	Version  string
	Battery  int
	Charging bool
	Wired    bool
	MaxDPI   int
	Set      Config
}

func (m Mouse) link() int {
	if m.Wired {
		return atWired
	}
	return atWireless
}

// Active und Rate gelten fuer die Verbindung, die gerade laeuft.
func (m Mouse) Active() int { return int(m.Set[m.link()] & 15) }
func (m Mouse) Rate() int {
	if i := int(m.Set[m.link()] >> 4); i < len(Rates) {
		return Rates[i]
	}
	return 0
}

func (m Mouse) WithRate(hz int) (Mouse, error) {
	i := slices.Index(Rates, hz)
	if i < 0 {
		return m, fmt.Errorf("Abtastrate %d Hz gibt es nicht (%v)", hz, Rates)
	}
	m.Set[m.link()] = byte(i)<<4 | m.Set[m.link()]&15
	return m, nil
}

func (m Mouse) WithActive(i int) (Mouse, error) {
	if i < 0 || i >= m.Set.Stages() {
		return m, fmt.Errorf("DPI-Stufe %d gibt es nicht (1–%d)", i+1, m.Set.Stages())
	}
	m.Set[m.link()] = m.Set[m.link()]&0xf0 | byte(i)
	return m, nil
}

// WithDPI setzt beide Achsen gleich und rundet auf 50.
func (m Mouse) WithDPI(i, dpi int) (Mouse, error) {
	if i < 0 || i >= m.Set.Stages() {
		return m, fmt.Errorf("DPI-Stufe %d gibt es nicht (1–%d)", i+1, m.Set.Stages())
	}
	if dpi < MinDPI || dpi > m.MaxDPI {
		return m, fmt.Errorf("DPI %d außerhalb %d–%d", dpi, MinDPI, m.MaxDPI)
	}
	d := uint16((dpi + 25) / 50 * 50)
	binary.LittleEndian.PutUint16(m.Set[atX+2*i:], d)
	binary.LittleEndian.PutUint16(m.Set[atY+2*i:], d)
	return m, nil
}

type features interface {
	SetFeature([]byte) error
	GetFeature([]byte) error
	Close() error
}

type mousePort struct {
	port features
	wait time.Duration
}

// frame: alles nach der Report-ID geht invertiert ueber die Leitung.
func frame(id, cmd byte, data []byte) []byte {
	n := 20
	if id == long {
		n = 64
	}
	b := make([]byte, n+1)
	b[1] = cmd
	copy(b[2:], data)
	for i := range b[1:] {
		b[i+1] ^= 0xff
	}
	b[0] = id
	return b
}

// query fragt und liest, bis dieselbe passende Antwort zweimal kommt: alle
// Befehle teilen sich einen Puffer, der auch halb gefuellt sein kann.
func (m mousePort) query(id, cmd byte, ok func([]byte) bool) ([]byte, error) {
	out := frame(id, cmd, nil)
	if err := m.port.SetFeature(out); err != nil {
		return nil, err
	}
	var last []byte
	sent := time.Now()
	for end := sent.Add(m.wait); time.Now().Before(end); {
		time.Sleep(25 * time.Millisecond)
		in := make([]byte, len(out))
		in[0] = id
		if err := m.port.GetFeature(in); err != nil {
			return nil, err
		}
		for i := range in[1:] {
			in[i+1] ^= 0xff
		}
		if in[1] != cmd || !ok(in[2:]) {
			// Ueber Funk geht manches verloren: noch einmal fragen.
			if time.Since(sent) > min(m.wait/8, 300*time.Millisecond) {
				if err := m.port.SetFeature(out); err != nil {
					return nil, err
				}
				sent = time.Now()
			}
			continue
		}
		if bytes.Equal(in, last) {
			return in[2:], nil
		}
		last = in
	}
	return nil, hidraw.ErrTimeout
}

func (m mousePort) config() (Config, error) {
	b, err := m.query(long, cmdRead, func(b []byte) bool { return Config(b).valid() })
	if err != nil {
		return Config{}, fmt.Errorf("Einstellungen lesen: %w", err)
	}
	return Config(b), nil
}

func (m mousePort) read(wired bool) (Mouse, error) {
	out := Mouse{Wired: wired}
	st, err := m.query(short, cmdStatus, func(b []byte) bool { return b[2] != 0 || b[3] != 0 })
	if errors.Is(err, hidraw.ErrTimeout) && !wired {
		return out, ErrAsleep
	}
	if err != nil {
		return out, err
	}
	id := binary.LittleEndian.Uint16(st[2:])
	mod, ok := models[id]
	if !ok {
		return out, fmt.Errorf("Modell %04x kenne ich nicht", id)
	}
	out.Name, out.MaxDPI = mod.name, mod.maxDPI
	out.Battery, out.Charging = min(int(st[9]), 100), st[10] == 1
	v, err := m.query(short, cmdVersion, func(b []byte) bool { return b[0] > 0 && b[0] < 19 })
	if err != nil {
		return out, err
	}
	out.Version = string(bytes.TrimRight(v[1:1+v[0]], "\x00"))
	out.Set, err = m.config()
	return out, err
}

// write schreibt nur auf einen frisch gelesenen, unveraenderten Stand.
func (m mousePort) write(want, base Config) error {
	if !want.valid() {
		return errors.New("Mausdaten beschädigt, nichts geschrieben")
	}
	now, err := m.config()
	if err != nil {
		return err
	}
	if now[0] != base[0] {
		return errors.New("die Maus steht inzwischen auf einem anderen Profil, nichts geschrieben")
	}
	for i := range want { // nur das Geaenderte uebernehmen
		if want[i] != base[i] {
			now[i] = want[i]
		}
	}
	if err := m.port.SetFeature(frame(long, cmdWrite, now[:])); err != nil {
		return err
	}
	for end := time.Now().Add(m.wait); time.Now().Before(end); {
		time.Sleep(60 * time.Millisecond)
		if got, err := m.config(); err == nil && got == now {
			return nil
		}
	}
	return errors.New("die Maus hat die Änderung nicht bestätigt")
}

func openMouse(path string, wired bool) (mousePort, error) {
	p, err := hidraw.Open(path)
	wait := 2500 * time.Millisecond
	if !wired { // Funk verliert ab und zu mehrere Antworten am Stueck
		wait *= 2
	}
	return mousePort{p, wait}, err
}
