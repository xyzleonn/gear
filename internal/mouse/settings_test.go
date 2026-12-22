package mouse

import (
	"encoding/hex"
	"testing"
	"time"
)

type mem struct {
	b      [256]byte
	writes int
}

func (*mem) Close() error { return nil }
func (d *mem) Exchange(o []byte, w time.Duration, match func([]byte) bool) ([]byte, error) {
	if o[1] != cmdRead && o[1] != cmdWrite {
		return fake{1}.Exchange(o, w, match)
	}
	r := append([]byte{}, o...)
	at, n := int(o[3])<<8|int(o[4]), int(o[5])
	if o[1] == cmdWrite {
		d.writes++
		copy(d.b[at:at+n], o[6:])
	} else {
		copy(r[6:6+n], d.b[at:])
	}
	if !match(r) {
		panic("passt nicht")
	}
	return r, nil
}

// Beginn des Speichers einer echten Fierce X.
func real(t *testing.T) (*mem, *Mouse) {
	b, err := hex.DecodeString("01540451035200550055" + "0451272700074f4f00b7" + "9f9f0017777700673f3f" + "44933f3f44933f3f4493" + "3f3f4493")
	if err != nil {
		t.Fatal(err)
	}
	d := &mem{}
	copy(d.b[:], b)
	return d, &Mouse{d}
}

func TestReadsRealMouse(t *testing.T) {
	_, m := real(t)
	s, err := m.Settings()
	if err != nil || s.validate() != nil {
		t.Fatal(err, s.validate())
	}
	if s.Rate() != 1000 || s.Stages() != 4 || s.Active() != 3 || s.LiftOff() != 1.0 {
		t.Fatal(s.Rate(), s.Stages(), s.Active(), s.LiftOff())
	}
	for i, want := range []int{400, 800, 1600, 1200, 3200} {
		if x, y := s.StageDPI(i); x != want || y != want {
			t.Errorf("Stufe %d: %d/%d statt %d", i+1, x, y, want)
		}
	}
}

func TestWriteChangesOnlyTarget(t *testing.T) {
	d, m := real(t)
	before := d.b
	s, _ := m.Settings()
	n, err := s.WithDPI(1, 850)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.SetSettings(n); err != nil {
		t.Fatal(err)
	}
	copy(before[0x10:0x14], d.b[0x10:0x14])
	if before != d.b {
		t.Fatal("fremde Bytes verändert")
	}
	if err := m.SetSettings(s); err != nil {
		t.Fatal(err)
	}
}

func TestDPICodec(t *testing.T) {
	for d := MinDPI; d <= MaxDPI; d += 10 {
		q := QuantizeDPI(d)
		if b, n := encodeDPI(q); decodeDPI(b, n) != q {
			t.Fatalf("%d -> %d", q, decodeDPI(b, n))
		}
	}
}

func TestStageAndRateChanges(t *testing.T) {
	_, m := real(t)
	s, _ := m.Settings()
	s, err := s.WithStages(2)
	if err != nil || s.Active() != 1 || s.validate() != nil {
		t.Fatal(err, s.Active())
	}
	if s, err = s.WithRate(8000); err != nil || s.Rate() != 8000 || s.validate() != nil {
		t.Fatal(err)
	}
	if s, err = s.WithLiftOff(1.7); err != nil || s.LiftOff() != 1.7 {
		t.Fatal(err)
	}
	if _, err = s.WithLiftOff(2.5); err == nil {
		t.Fatal("2,5 mm angenommen")
	}
}
