// Package mouse spricht das Compx-Protokoll am ATK-8K-Dongle.
package mouse

import (
	"errors"
	"fmt"
	"time"

	"gear/internal/hidraw"
)

const (
	Vendor  = 0x373b
	Product = 0x101b

	reportID = 0x08

	cmdOnline  = 0x03
	cmdBattery = 0x04
	cmdModel   = 0x10
	cmdVersion = 0x12
)

// ErrAsleep: der Dongle antwortet, die Maus nicht.
var ErrAsleep = errors.New("Maus schläft oder ist aus, bitte kurz bewegen")

// Usage Page 0xFF02, Usage 2, Report-ID 8
var marker = []byte{0x06, 0x02, 0xff, 0x09, 0x02, 0xa1, 0x01, 0x85, reportID}

type exchanger interface {
	Exchange(out []byte, wait time.Duration, match func([]byte) bool) ([]byte, error)
	Close() error
}

type Mouse struct{ port exchanger }

// Paths nennt die angesteckten Dongles, um Aenderungen zu bemerken.
func Paths() []string { return hidraw.All(Vendor, Product, marker) }

func Open() (*Mouse, error) {
	path, err := hidraw.Find(Vendor, Product, marker)
	if err != nil {
		return nil, err
	}
	p, err := hidraw.Open(path)
	if err != nil {
		return nil, err
	}
	return &Mouse{p}, nil
}

func (m *Mouse) Close() error { return m.port.Close() }

func frame(cmd byte) [17]byte {
	f := [17]byte{0: reportID, 1: cmd}
	f[16] = checksum(f[:16])
	return f
}

func checksum(b []byte) byte {
	s := byte(0x55)
	for _, x := range b {
		s -= x
	}
	return s
}

func (m *Mouse) query(cmd byte) ([]byte, error) {
	f := frame(cmd)
	r, err := m.port.Exchange(f[:], time.Second, func(b []byte) bool {
		return len(b) >= 17 && b[0] == reportID && b[1] == cmd
	})
	if err != nil {
		return nil, err
	}
	if r[2] != 0 {
		return nil, fmt.Errorf("Befehl %#02x abgelehnt (Status %d)", cmd, r[2])
	}
	return r[6:16], nil
}

type Info struct {
	CID, MID byte
	Battery  int
	Charging bool
	Version  string
}

// Info liest Modell, Akku und Firmware. Sendet nur Lesebefehle.
func (m *Mouse) Info() (Info, error) {
	var i Info
	on, err := m.query(cmdOnline)
	if err != nil {
		return i, err
	}
	if on[0] == 0 {
		return i, ErrAsleep
	}
	id, err := m.query(cmdModel)
	if err != nil {
		return i, err
	}
	bat, err := m.query(cmdBattery)
	if err != nil {
		return i, err
	}
	ver, err := m.query(cmdVersion)
	if err != nil {
		return i, err
	}
	return Info{id[0], id[1], int(bat[0]), bat[1] != 0, fmt.Sprintf("%x.%02x", ver[0], ver[1])}, nil
}
