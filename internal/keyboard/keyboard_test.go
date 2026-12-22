package keyboard

import (
	"testing"
	"time"

	"gear/internal/hidraw"
)

type fake struct {
	light  [packetSize]byte
	ignore bool
	sent   [][]byte
}

func (f *fake) Close() error { return nil }
func (f *fake) Exchange(out []byte, _ time.Duration, match func([]byte) bool) ([]byte, error) {
	f.sent = append(f.sent, out)
	r := make([]byte, 384)
	copy(r, out[1:])
	switch out[1] {
	case cmdGetValue:
		r[5], r[6] = 0x02, 0x01
	case cmdGetLight:
		copy(r[2:], f.light[2:])
	case cmdSetLight:
		if !f.ignore {
			copy(f.light[2:], out[3:])
		}
	}
	if !match(r) {
		return nil, hidraw.ErrTimeout
	}
	return r, nil
}

func newFake() *fake {
	return &fake{light: [packetSize]byte{0, 0, 3, 9, 50, 1, 2, 3, 80, 1, 77}}
}

func TestVersion(t *testing.T) {
	f := newFake()
	v, err := (&Keyboard{f, nil}).Version()
	if err != nil || v != "2.01" {
		t.Fatalf("%q %v", v, err)
	}
	if len(f.sent[0]) != 33 || f.sent[0][0] != 0 || f.sent[0][1] != 2 || f.sent[0][2] != 0x96 {
		t.Fatalf("Paket falsch: % x", f.sent[0])
	}
}

func TestSetAndRestoreLight(t *testing.T) {
	f := newFake()
	before := f.light
	k := &Keyboard{f, nil}
	old, err := k.Light()
	if err != nil {
		t.Fatal(err)
	}
	if old.Effect() != 3 || old.Speed() != 50 || old.Brightness() != 80 || old.Color() != [3]byte{1, 2, 3} {
		t.Fatal(old)
	}
	if err := k.SetLight(old.WithColor([3]byte{255, 0, 0})); err != nil {
		t.Fatal(err)
	}
	if [3]byte(f.light[5:8]) != [3]byte{255, 0, 0} || f.light[2] != 3 || f.light[10] != 77 {
		t.Fatal(f.light)
	}
	if err := k.SetLight(old); err != nil {
		t.Fatal(err)
	}
	if f.light != before {
		t.Fatalf("nicht wiederhergestellt: %v", f.light)
	}
}

func TestSetLightDetectsIgnoredWrite(t *testing.T) {
	f := newFake()
	f.ignore = true
	k := &Keyboard{f, nil}
	old, _ := k.Light()
	if k.SetLight(old.WithColor([3]byte{255, 0, 0})) == nil {
		t.Fatal("ignorierter Schreibbefehl nicht erkannt")
	}
}
