package pods

import (
	"bytes"
	"encoding/hex"
	"errors"
	"os"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

func packet(t *testing.T, s string) []byte {
	b, err := hex.DecodeString(strings.ReplaceAll(s, " ", ""))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// Beispielpakete aus der LibrePods-Beschreibung.
func TestPackets(t *testing.T) {
	var s State
	if !s.take(packet(t, "04 00 04 00 04 00 03 02 01 64 02 01 04 01 63 01 01 08 01 11 04 01")) || len(s.Parts) != 3 {
		t.Fatal(s)
	}
	if s.Parts[0] != (Part{"Rechts", 100, false, false}) || s.Parts[1] != (Part{"Links", 99, true, false}) || !s.Parts[2].Away {
		t.Error(s.Parts)
	}
	if len(s.Modes()) != 3 {
		t.Error("Adaptiv ohne bekanntes Modell")
	}
	if !s.take(packet(t, "04 00 04 00 09 00 0D 04 00 00 00")) || s.Mode != Adaptive || len(s.Modes()) != 4 {
		t.Error(s.Mode)
	}
	if !s.take(append(packet(t, "04 00 04 00 1D 00 02 00"), "AirPods Pro\x00A2084\x00Apple\x00"...)) || s.Model != "A2084" {
		t.Error(s.Model)
	}
	// Fremdes, Kurzes und Abgeschnittenes aendert nichts und stuerzt nicht ab.
	before := s.Mode
	for _, x := range []string{"", "04 00 04 00", "04 00 04 00 04 00", "04 00 04 00 04 00 03 02 01", "04 00 04 00 09 00 0D", "04 00 04 00 09 00 0D 09 00 00 00", "04 00 04 00 09 00 28 01 00 00 00", "01 02 03 04 05 06 07 08"} {
		if s.take(packet(t, x)) {
			t.Errorf("%q angenommen", x)
		}
	}
	if s.Mode != before || len(s.Parts) != 3 {
		t.Error("Stand verändert")
	}
}

func TestOnlyPairedAirPodsAreListed(t *testing.T) {
	d, err := parse([]byte(`{"type":"x","data":[{
"/org/bluez/hci1":{"org.bluez.Adapter1":{"Address":{"type":"s","data":"00:00:00:00:00:01"}}},
"/a":{"org.bluez.Device1":{"Address":{"type":"s","data":"00:11:22:33:44:55"},"Alias":{"type":"s","data":"Pro"},"Paired":{"type":"b","data":true},"Connected":{"type":"b","data":true},"UUIDs":{"type":"as","data":["74ec2172-0bad-4d01-8f77-997b2be0722a"]}},"org.bluez.Battery1":{"Percentage":{"type":"y","data":70}}},
"/b":{"org.bluez.Device1":{"Address":{"type":"s","data":"00:11:22:33:44:56"},"Alias":{"type":"s","data":"Max"},"Paired":{"type":"b","data":true},"Icon":{"type":"s","data":"audio-headphones"},"Modalias":{"type":"s","data":"bluetooth:v004Cp200Ad0100"}}},
"/c":{"org.bluez.Device1":{"Alias":{"type":"s","data":"iPhone"},"Paired":{"type":"b","data":true},"Icon":{"type":"s","data":"phone"},"Modalias":{"type":"s","data":"bluetooth:v004Cp7000d0100"}}},
"/d":{"org.bluez.Device1":{"Alias":{"type":"s","data":"Nachbar"},"Paired":{"type":"b","data":false},"UUIDs":{"type":"as","data":["74ec2172-0bad-4d01-8f77-997b2be0722a"]}}}}]}`))
	if err != nil || len(d) != 2 || d[0].Name != "Max" || d[0].Battery != -1 || d[1].Battery != 70 || !d[1].Connected {
		t.Fatal(err, d)
	}
	if m, err := d[1].mac(); err != nil || m != [6]byte{0, 0x11, 0x22, 0x33, 0x44, 0x55} {
		t.Fatal(m, err)
	}
}

// Direkt nach dem Verbinden bleiben die AirPods manchmal stumm. Dann darf
// greet nicht so tun, als waere alles gut.
func TestGreet(t *testing.T) {
	pair := func() (*Session, *os.File) {
		fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_SEQPACKET|unix.SOCK_NONBLOCK, 0)
		if err != nil {
			t.Fatal(err)
		}
		s, far := &Session{f: os.NewFile(uintptr(fds[0]), "a")}, os.NewFile(uintptr(fds[1]), "b")
		t.Cleanup(func() { s.Close(); far.Close() })
		return s, far
	}
	s, _ := pair()
	if err := s.greet(); !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Error("stumm:", err)
	}
	s, far := pair()
	if _, err := far.Write(packet(t, "01 00 04 00 00 00 01 00 03 00 00 00 00 00 00 00 00 00")); err != nil {
		t.Fatal(err)
	}
	if err := s.greet(); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 64)
	for _, want := range [][]byte{handshake, features, notify} {
		if n, err := far.Read(buf); err != nil || !bytes.Equal(buf[:n], want) {
			t.Errorf("% x statt % x (%v)", buf[:n], want, err)
		}
	}
}
