package aura

import (
	"bytes"
	"testing"
	"time"

	"gear/internal/hidraw"
	"gear/internal/keyboard"
)

type fake struct {
	types []byte // Art je Kanal
	at    byte
	sent  [][]byte
}

func (f *fake) Send(b []byte) error {
	if b[1] == cmdSelect {
		f.at = b[2]
	} else {
		f.sent = append(f.sent, bytes.Clone(b))
	}
	return nil
}

func (f *fake) Exchange(_ []byte, _ time.Duration, match func([]byte) bool) ([]byte, error) {
	r := packet(cmdSelect, f.at, 0, 0, 1)
	if int(f.at) < len(f.types) {
		r[3] = f.types[f.at]
	}
	if !match(r) {
		return nil, hidraw.ErrTimeout
	}
	return r, nil
}

func (f *fake) Close() error { return nil }

// Anschluesse wie am B550-A: zweimal 12 V, einmal adressierbar.
func TestSetCoversEveryHeaderAndNeverSaves(t *testing.T) {
	f := &fake{types: []byte{0x10, 0x11, 0x20}}
	if err := (&Board{f}).Set(Light{1, keyboard.RGB{200, 100, 50}, 50}); err != nil {
		t.Fatal(err)
	}
	want := [][]byte{
		packet(0x52, 0x53, 0, 1),
		packet(0x35, 0, 0, 0, 1), packet(0x35, 1, 0, 0, 1), packet(0x35, 2, 0, 0, 1),
		packet(0x36, 0, 7, 0, 100, 50, 25, 100, 50, 25, 100, 50, 25),
	}
	if len(f.sent) != len(want) {
		t.Fatal(len(f.sent))
	}
	for i := range want {
		if !bytes.Equal(f.sent[i], want[i]) {
			t.Errorf("Paket %d: %x", i, f.sent[i])
		}
	}
}

func TestColourlessEffectSendsNoColour(t *testing.T) {
	f := &fake{types: []byte{0x20}}
	if err := (&Board{f}).Set(Light{Effect: 5}); err != nil {
		t.Fatal(err)
	}
	if last := f.sent[len(f.sent)-1]; last[1] != cmdEffect || last[5] != 5 {
		t.Fatalf("%x", last)
	}
}

func TestNoHeadersIsAnError(t *testing.T) {
	f := &fake{}
	if (&Board{f}).Set(Default) == nil || len(f.sent) != 0 {
		t.Fatal("ohne Anschlüsse geschrieben")
	}
}
