// Package hidraw findet und oeffnet /dev/hidraw-Geraete ohne cgo.
package hidraw

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// ErrTimeout: das Geraet hat nicht rechtzeitig passend geantwortet.
var ErrTimeout = errors.New("keine passende Antwort vom Gerät")

// ErrNotFound: das Geraet ist nicht angesteckt.
var ErrNotFound = errors.New("nicht gefunden")

// Find liefert den Geraetepfad, dessen USB-ID passt und dessen
// Report-Descriptor die Bytefolge marker enthaelt.
func Find(vendor, product uint16, marker []byte) (string, error) {
	return findIn("/sys/class/hidraw", vendor, product, marker)
}

func findIn(root string, vendor, product uint16, marker []byte) (string, error) {
	all, err := allIn(root, vendor, product, marker)
	if err != nil {
		return "", err
	}
	if len(all) == 0 {
		return "", fmt.Errorf("Gerät %04x:%04x %w", vendor, product, ErrNotFound)
	}
	return all[0], nil
}

// All liefert jedes passende Geraet, etwa zwei gleiche Empfaenger.
func All(vendor, product uint16, marker []byte) []string {
	all, _ := allIn("/sys/class/hidraw", vendor, product, marker)
	return all
}

func allIn(root string, vendor, product uint16, marker []byte) ([]string, error) {
	var out []string
	want := fmt.Sprintf(":%08X:%08X", vendor, product)
	dirs, err := filepath.Glob(filepath.Join(root, "hidraw*"))
	if err != nil {
		return nil, err
	}
	for _, d := range dirs {
		ue, err := os.ReadFile(filepath.Join(d, "device", "uevent"))
		if err != nil || !strings.Contains(string(ue), want) {
			continue
		}
		desc, err := os.ReadFile(filepath.Join(d, "device", "report_descriptor"))
		if err == nil && bytes.Contains(desc, marker) {
			out = append(out, "/dev/"+filepath.Base(d))
		}
	}
	return out, nil
}

// Port ist ein geoeffnetes Geraet.
type Port struct{ f *os.File }

func Open(path string) (*Port, error) {
	f, err := os.OpenFile(path, os.O_RDWR|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	return &Port{f}, nil
}

func (p *Port) Close() error { return p.f.Close() }

// Send schickt out, ohne auf eine Antwort zu warten.
func (p *Port) Send(out []byte) error {
	if err := p.f.SetDeadline(time.Now().Add(time.Second)); err != nil {
		return err
	}
	if _, err := p.f.Write(out); err != nil {
		return fmt.Errorf("senden: %w", err)
	}
	return nil
}

// Exchange sendet out (erstes Byte: Report-ID) und wartet auf den ersten
// Bericht, den match annimmt. Andere Berichte werden uebergangen.
func (p *Port) Exchange(out []byte, wait time.Duration, match func([]byte) bool) ([]byte, error) {
	if err := p.f.SetDeadline(time.Now().Add(wait)); err != nil {
		return nil, err
	}
	if _, err := p.f.Write(out); err != nil {
		return nil, fmt.Errorf("senden: %w", err)
	}
	buf := make([]byte, 1024)
	for {
		n, err := p.f.Read(buf)
		if errors.Is(err, os.ErrDeadlineExceeded) {
			return nil, ErrTimeout
		}
		if err != nil {
			return nil, fmt.Errorf("lesen: %w", err)
		}
		if match(buf[:n]) {
			return bytes.Clone(buf[:n]), nil
		}
	}
}

// SetFeature und GetFeature uebertragen Feature-Reports. Erstes Byte: Report-ID.
func (p *Port) SetFeature(b []byte) error { return p.feature(0x06, b) }
func (p *Port) GetFeature(b []byte) error { return p.feature(0x07, b) }

func (p *Port) feature(nr uintptr, b []byte) error {
	c, err := p.f.SyscallConn()
	if err != nil {
		return err
	}
	var no syscall.Errno
	// _IOC(READ|WRITE, 'H', nr, len)
	req := 3<<30 | uintptr(len(b))<<16 | 'H'<<8 | nr
	if err := c.Control(func(fd uintptr) {
		_, _, no = syscall.Syscall(syscall.SYS_IOCTL, fd, req, uintptr(unsafe.Pointer(&b[0])))
	}); err != nil {
		return err
	}
	if no != 0 {
		return fmt.Errorf("Feature-Report: %w", no)
	}
	return nil
}
