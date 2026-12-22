package mouse

import (
	"errors"
	"testing"
	"time"
)

type fake struct{ online byte }

func (f fake) Close() error { return nil }
func (f fake) Exchange(out []byte, _ time.Duration, match func([]byte) bool) ([]byte, error) {
	r := make([]byte, 17)
	copy(r, out)
	switch out[1] {
	case cmdOnline:
		r[6] = f.online
	case cmdModel:
		r[6], r[7] = 2, 44
	case cmdBattery:
		r[6], r[7] = 80, 1
	case cmdVersion:
		r[6], r[7] = 3, 1
	}
	if !match(r) {
		return nil, errors.New("passt nicht")
	}
	return r, nil
}

func TestChecksum(t *testing.T) {
	// Dokumentiertes Beispiel aus dem Compx-Protokoll
	b := []byte{8, 8, 0, 0, 0x60, 4, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}
	if c := checksum(b); c != 0xe1 {
		t.Fatalf("%#x", c)
	}
}

func TestInfo(t *testing.T) {
	i, err := (&Mouse{fake{1}}).Info()
	if err != nil || i != (Info{2, 44, 80, true, "3.01"}) {
		t.Fatal(i, err)
	}
	if _, err := (&Mouse{fake{0}}).Info(); !errors.Is(err, ErrAsleep) {
		t.Fatal(err)
	}
}
