// Package keyboard spricht das Konfigurationsprotokoll der ATK RS6 Plus.
package keyboard

import (
	"bytes"
	"errors"
	"fmt"
	"time"

	"gear/internal/hidraw"
)

const (
	Vendor  = 0x373b
	Product = 0x120f

	packetSize = 32

	cmdGetValue = 0x02
	cmdSetLight = 0x07
	cmdGetLight = 0x08
	subCustom   = 0x96
	subLight    = 0x41
)

// Usage Page 0xFF60, Usage 0x61
var marker = []byte{0x06, 0x60, 0xff, 0x09, 0x61}

type exchanger interface {
	Exchange(out []byte, wait time.Duration, match func([]byte) bool) ([]byte, error)
	Close() error
}

type Keyboard struct {
	port  exchanger
	pause func(time.Duration)
}

// Paths nennt die angesteckten Tastaturen, um Aenderungen zu bemerken.
func Paths() []string { return hidraw.All(Vendor, Product, marker) }

func Open() (*Keyboard, error) {
	path, err := hidraw.Find(Vendor, Product, marker)
	if err != nil {
		return nil, err
	}
	p, err := hidraw.Open(path)
	if err != nil {
		return nil, err
	}
	return &Keyboard{p, time.Sleep}, nil
}

func (k *Keyboard) Close() error { return k.port.Close() }

func (k *Keyboard) send(packet [packetSize]byte) ([]byte, error) {
	out := append([]byte{0}, packet[:]...) // Report-ID 0
	// Bei Befehlen mit Unterbefehl muss auch der uebereinstimmen, sonst
	// koennte eine verspaetete Antwort falsch zugeordnet werden.
	head := 2
	if packet[1] == subCustom || packet[1] == subGetColors || packet[0] == cmdGetKeymap {
		head = 3
	}
	r, err := k.port.Exchange(out, time.Second, func(b []byte) bool {
		return len(b) >= packetSize && bytes.Equal(b[:head], packet[:head])
	})
	return r, err
}

// Version liest die Firmware-Version, z. B. "2.01".
func (k *Keyboard) Version() (string, error) {
	r, err := k.send([packetSize]byte{cmdGetValue, subCustom})
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x.%02x", r[5], r[6]), nil
}

// Light ist der vollstaendige Lichtzustand. Unbekannte Bytes bleiben
// erhalten, damit Zuruecksetzen exakt ist.
type Light struct{ raw [packetSize]byte }

func (l Light) Effect() byte     { return l.raw[2] }
func (l Light) Speed() byte      { return l.raw[4] }
func (l Light) Color() [3]byte   { return [3]byte(l.raw[5:8]) }
func (l Light) Brightness() byte { return l.raw[8] }
func (l Light) Colorful() byte   { return l.raw[9] }

func (l Light) WithColor(c [3]byte) Light {
	copy(l.raw[5:8], c[:])
	l.raw[9] = 0
	return l
}

func (l Light) String() string {
	c := l.Color()
	return fmt.Sprintf("Effekt %d, Farbe #%02x%02x%02x, Helligkeit %d, Tempo %d, Bunt %d",
		l.Effect(), c[0], c[1], c[2], l.Brightness(), l.Speed(), l.Colorful())
}

func (l Light) Raw() []byte { return l.raw[:] }

func (k *Keyboard) Light() (Light, error) {
	var l Light
	r, err := k.send([packetSize]byte{cmdGetLight, subLight})
	if err != nil {
		return l, err
	}
	copy(l.raw[:], r)
	return l, nil
}

// SetLight setzt das Licht und prueft es durch Zuruecklesen. Die Tastatur
// behaelt den Wert auch ohne Strom.
func (k *Keyboard) SetLight(l Light) error {
	p := l.raw
	p[0], p[1] = cmdSetLight, subLight
	if _, err := k.send(p); err != nil {
		return err
	}
	got, err := k.Light()
	if err != nil {
		return err
	}
	if [8]byte(got.raw[2:10]) != [8]byte(l.raw[2:10]) {
		return errors.New("Tastatur meldet andere Lichtwerte als gesendet: " + got.String())
	}
	return nil
}
