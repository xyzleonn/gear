package pods

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"time"

	"golang.org/x/sys/unix"
)

const psm = 0x1001

var (
	header    = []byte{4, 0, 4, 0}
	handshake = []byte{0, 0, 4, 0, 1, 0, 2, 0, 0, 0, 0, 0, 0, 0, 0, 0}
	features  = []byte{4, 0, 4, 0, 0x4d, 0, 0xff, 0, 0, 0, 0, 0, 0, 0} // schaltet "Adaptiv" frei
	notify    = []byte{4, 0, 4, 0, 0x0f, 0, 0xff, 0xff, 0xff, 0xff}
)

const (
	opBattery = 0x04
	opControl = 0x09
	opInfo    = 0x1d
	idMode    = 0x0d
)

type Mode byte

const (
	Off Mode = iota + 1
	Cancelling
	Transparency
	Adaptive
)

var names = []string{"unbekannt", "Aus", "Geräusche unterdrücken", "Transparenz", "Adaptiv"}

func (m Mode) String() string {
	if int(m) < len(names) {
		return names[m]
	}
	return names[0]
}

// Part ist ein Teil mit eigenem Akku.
type Part struct {
	Name     string
	Level    int
	Charging bool
	Away     bool // meldet sich nicht, z. B. geschlossenes Case
}

// State ist, was die AirPods bisher gemeldet haben.
type State struct {
	Parts []Part
	Mode  Mode // 0: nichts gemeldet
	Model string
}

// Modellnummern, die "Adaptiv" koennen: Pro 2, Pro 3 und AirPods 4 mit ANC.
var adaptive = []string{"A2698", "A2699", "A2931", "A3047", "A3048", "A3049", "A3055", "A3056", "A3057", "A3063", "A3064", "A3065"}

func (s State) Modes() []Mode {
	out := []Mode{Off, Cancelling, Transparency}
	for _, m := range adaptive {
		if m == s.Model {
			return append(out, Adaptive)
		}
	}
	if s.Mode == Adaptive {
		out = append(out, Adaptive)
	}
	return out
}

// take wertet ein Paket aus und sagt, ob sich etwas geaendert hat.
func (s *State) take(b []byte) bool {
	if len(b) < 7 || !bytes.HasPrefix(b, header) {
		return false
	}
	body := b[6:]
	switch binary.LittleEndian.Uint16(b[4:]) {
	case opBattery:
		var parts []Part
		for i, rest := 0, body[1:]; i < int(body[0]) && len(rest) >= 5; i, rest = i+1, rest[5:] {
			name := map[byte]string{1: "Akku", 2: "Rechts", 4: "Links", 8: "Case"}[rest[0]]
			if name == "" {
				continue
			}
			parts = append(parts, Part{name, int(rest[2]), rest[3] == 1, rest[3] == 4})
		}
		if len(parts) == 0 {
			return false
		}
		s.Parts = parts
	case opControl:
		if len(body) < 2 || body[0] != idMode || body[1] < byte(Off) || body[1] > byte(Adaptive) {
			return false
		}
		s.Mode = Mode(body[1])
	case opInfo:
		if s.Model != "" {
			return false
		}
		for f := range bytes.SplitSeq(body, []byte{0}) {
			if len(f) == 5 && f[0] == 'A' && len(bytes.Trim(f[1:], "0123456789")) == 0 {
				s.Model = string(f)
				return true
			}
		}
		return false
	default:
		return false
	}
	return true
}

// Session ist eine offene Verbindung. Next und Set duerfen gleichzeitig laufen.
type Session struct {
	f     *os.File
	state State
}

// Dial oeffnet die Verbindung. Kurz nach dem Verbinden nehmen die AirPods sie
// zwar an, antworten aber nicht: dann hilft nur eine neue.
func Dial(d Device) (*Session, error) {
	mac, err := d.mac()
	if err != nil {
		return nil, err
	}
	for try := 0; ; try++ {
		s, err := open(mac)
		if err == nil {
			if err = s.greet(); err == nil {
				return s, nil
			}
			_ = s.Close()
		}
		if try == 3 {
			return nil, fmt.Errorf("AirPods antworten nicht: %w", err)
		}
		time.Sleep(500 * time.Millisecond)
	}
}

func open(mac [6]byte) (*Session, error) {
	fd, err := unix.Socket(unix.AF_BLUETOOTH, unix.SOCK_SEQPACKET|unix.SOCK_CLOEXEC, unix.BTPROTO_L2CAP)
	if err != nil {
		return nil, err
	}
	_ = unix.SetsockoptTimeval(fd, unix.SOL_SOCKET, unix.SO_SNDTIMEO, &unix.Timeval{Sec: 6})
	err = unix.Connect(fd, &unix.SockaddrL2{PSM: psm, Addr: mac})
	if err == nil {
		err = unix.SetNonblock(fd, true)
	}
	if err != nil {
		_ = unix.Close(fd)
		return nil, err
	}
	return &Session{f: os.NewFile(uintptr(fd), "airpods")}, nil
}

// greet meldet sich an. Erst nach der Antwort darauf hoeren die AirPods zu.
func (s *Session) greet() error {
	if _, err := s.f.Write(handshake); err != nil {
		return err
	}
	if err := s.f.SetReadDeadline(time.Now().Add(1500 * time.Millisecond)); err != nil {
		return err
	}
	buf := make([]byte, 8192)
	n, err := s.f.Read(buf)
	if err != nil {
		return err
	}
	s.state.take(buf[:n])
	for _, p := range [][]byte{features, notify} {
		if _, err := s.f.Write(p); err != nil {
			return err
		}
		time.Sleep(150 * time.Millisecond)
	}
	return s.f.SetReadDeadline(time.Time{})
}

func (s *Session) Close() error { return s.f.Close() }

// Next wartet auf die naechste Aenderung.
func (s *Session) Next() (State, error) {
	buf := make([]byte, 8192)
	for {
		n, err := s.f.Read(buf)
		if err != nil {
			return s.state, err
		}
		if s.state.take(buf[:n]) {
			return s.state, nil
		}
	}
}

// Set waehlt den Modus. Ob es geklappt hat, meldet Next.
func (s *Session) Set(m Mode) error {
	_, err := s.f.Write([]byte{4, 0, 4, 0, opControl, 0, idMode, byte(m), 0, 0, 0})
	return err
}

// Ask liest den Stand einmal; want sagt, wann er genuegt.
func (s *Session) Ask(limit time.Duration, want func(State) bool) (State, error) {
	if err := s.f.SetReadDeadline(time.Now().Add(limit)); err != nil {
		return s.state, err
	}
	for {
		st, err := s.Next()
		if errors.Is(err, os.ErrDeadlineExceeded) {
			return st, errors.New("AirPods haben nicht rechtzeitig geantwortet")
		}
		if err != nil || want(st) {
			return st, err
		}
	}
}
