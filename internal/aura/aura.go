// Package aura spricht mit dem Lichtcontroller auf ASUS-Mainboards
// (0b05:1939). Die Befehle entsprechen denen von OpenRGB. Der Controller
// verraet seine eingestellte Farbe nicht, deshalb merkt gear sie sich selbst.
package aura

import (
	"errors"
	"fmt"
	"time"

	"gear/internal/hidraw"
	"gear/internal/keyboard"
)

const (
	vendor, product = 0x0b05, 0x1939
	report          = 0xEC
	packetSize      = 65

	cmdSelect   = 0x31 // Kanal waehlen, zugleich Kennung der Antwort
	cmdDescribe = 0xB1
	cmdEffect   = 0x35
	cmdColor    = 0x36
	cmdCommit   = 0x3F

	typeFixed, typeAddressable = 0x10, 0x20
)

// Report-Descriptor der Schnittstelle: Vendor-Seite ff72, Bericht EC.
var marker = []byte{0x06, 0x72, 0xff, 0x09, 0xa1}

type Effect struct {
	ID    byte
	Name  string
	Color bool
}

var Effects = []Effect{
	{0, "Aus", false},
	{1, "Einfarbig", true},
	{2, "Atmen", true},
	{3, "Blinken", true},
	{4, "Farbkreis", false},
	{5, "Regenbogen", false},
	{7, "Lauflicht weich", true},
	{9, "Lauflicht", true},
	{11, "Farbwelle", false},
}

func EffectByID(id byte) Effect {
	for _, e := range Effects {
		if e.ID == id {
			return e
		}
	}
	return Effects[0]
}

// Light ist die Einstellung fuer alle Anschluesse zusammen.
type Light struct {
	Effect     byte
	Color      keyboard.RGB
	Brightness byte // 0 bis 100
}

// Default ist ein ruhiges Warmweiss.
var Default = Light{1, keyboard.RGB{255, 180, 107}, 100}

func (l Light) String() string {
	e := EffectByID(l.Effect)
	if !e.Color {
		return e.Name
	}
	return fmt.Sprintf("%s, %s, %d %%", e.Name, l.Color, l.Brightness)
}

type port interface {
	Send([]byte) error
	Exchange([]byte, time.Duration, func([]byte) bool) ([]byte, error)
	Close() error
}

type Board struct{ p port }

// Present sagt, ob ein solcher Controller da ist.
func Present() bool {
	_, err := hidraw.Find(vendor, product, marker)
	return err == nil
}

func Open() (*Board, error) {
	path, err := hidraw.Find(vendor, product, marker)
	if err != nil {
		return nil, err
	}
	p, err := hidraw.Open(path)
	if err != nil {
		return nil, err
	}
	return &Board{p}, nil
}

func (b *Board) Close() error { return b.p.Close() }

func packet(v ...byte) []byte {
	out := make([]byte, packetSize)
	out[0] = report
	copy(out[1:], v)
	return out
}

func (b *Board) send(v ...byte) error {
	defer time.Sleep(5 * time.Millisecond) // der Controller braucht kurz Luft
	return b.p.Send(packet(v...))
}

// channels liefert die Kanaele, die der Controller meldet.
func (b *Board) channels() ([]byte, error) {
	var out []byte
	for c := range byte(16) {
		if err := b.send(cmdSelect, c); err != nil {
			return nil, err
		}
		r, err := b.p.Exchange(packet(cmdDescribe), 500*time.Millisecond, func(r []byte) bool {
			return len(r) > 5 && r[0] == report && r[1] == cmdSelect && r[2] == c
		})
		if err != nil {
			return nil, err
		}
		t := r[3] & 0xF0
		if r[3] == 0 {
			break
		}
		if t == typeFixed || t == typeAddressable {
			out = append(out, c)
		}
	}
	if len(out) == 0 {
		return nil, errors.New("Controller meldet keine Anschlüsse")
	}
	return out, nil
}

// Set stellt alle Anschluesse ein. Das gilt, bis der Strom weg ist; erst
// Commit macht es dauerhaft.
func (b *Board) Set(l Light) error {
	ch, err := b.channels()
	if err != nil {
		return err
	}
	if err := b.send(0x52, 0x53, 0, 1); err != nil { // Protokoll "Gen 1", wie OpenRGB
		return err
	}
	time.Sleep(50 * time.Millisecond)
	e := EffectByID(l.Effect)
	for _, c := range ch {
		if err := b.send(cmdEffect, c, 0, 0, e.ID); err != nil {
			return err
		}
	}
	if !e.Color {
		return nil
	}
	// Jeder Anschluss hat einen Farbplatz, die Maske waehlt alle aus.
	n := min(len(ch), 16)
	mask := 1<<n - 1
	v := []byte{cmdColor, byte(mask >> 8), byte(mask), 0}
	for range n {
		for _, x := range l.Color {
			v = append(v, byte(int(x)*int(min(l.Brightness, 100))/100))
		}
	}
	return b.send(v...)
}

// Commit speichert den Stand im Controller. Nur auf Wunsch, der Speicher
// vertraegt nicht beliebig viele Schreibvorgaenge.
func (b *Board) Commit() error { return b.send(cmdCommit, 0x55) }
