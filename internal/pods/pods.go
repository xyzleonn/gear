// Package pods steuert AirPods. BlueZ verbindet sie, Akku und Modus laufen
// ueber Apples eigenes Protokoll (L2CAP, PSM 0x1001). Beschrieben ist es bei
// LibrePods: https://github.com/kavishdevar/librepods
package pods

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os/exec"
	"slices"
	"strings"
	"time"
)

const service = "74ec2172-0bad-4d01-8f77-997b2be0722a"

// Device ist ein gekoppelter Kopfhoerer.
type Device struct {
	Path, Addr, Name string
	Connected        bool
	Battery          int // von BlueZ, -1: unbekannt
}

type props map[string]struct{ Data json.RawMessage }

func get[T any](p props, key string) T {
	var v T
	_ = json.Unmarshal(p[key].Data, &v)
	return v
}

func parse(b []byte) ([]Device, error) {
	var in struct{ Data []map[string]map[string]props }
	if err := json.Unmarshal(b, &in); err != nil || len(in.Data) == 0 {
		return nil, errors.Join(errors.New("unerwartete Antwort von BlueZ"), err)
	}
	var out []Device
	for path, ifs := range in.Data[0] {
		p := ifs["org.bluez.Device1"]
		if p == nil || !get[bool](p, "Paired") {
			continue
		}
		apple := strings.HasPrefix(get[string](p, "Modalias"), "bluetooth:v004C") && strings.HasPrefix(get[string](p, "Icon"), "audio-head")
		if !apple && !slices.Contains(get[[]string](p, "UUIDs"), service) {
			continue
		}
		d := Device{Path: path, Addr: get[string](p, "Address"), Name: get[string](p, "Alias"), Connected: get[bool](p, "Connected"), Battery: -1}
		if b := ifs["org.bluez.Battery1"]; b != nil {
			d.Battery = get[int](b, "Percentage")
		}
		out = append(out, d)
	}
	slices.SortFunc(out, func(a, b Device) int { return strings.Compare(a.Name+a.Addr, b.Name+b.Addr) })
	return out, nil
}

func bus(limit time.Duration, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	b, err := exec.CommandContext(ctx, "busctl", append([]string{"--system", "--json=short", fmt.Sprintf("--timeout=%d", int(limit.Seconds()))}, args...)...).Output()
	var bad *exec.ExitError
	if errors.As(err, &bad) {
		if s := strings.TrimSpace(string(bad.Stderr)); s != "" {
			return b, errors.New(s)
		}
	}
	return b, err
}

// List nennt alle gekoppelten AirPods.
func List() ([]Device, error) {
	b, err := bus(5*time.Second, "call", "org.bluez", "/", "org.freedesktop.DBus.ObjectManager", "GetManagedObjects")
	if err != nil {
		return nil, fmt.Errorf("Bluetooth: %w", err)
	}
	return parse(b)
}

func (d Device) Connect() error {
	if _, err := bus(25*time.Second, "call", "org.bluez", d.Path, "org.bluez.Device1", "Connect"); err != nil {
		return fmt.Errorf("%s nicht erreichbar, Case offen und in der Nähe? (%w)", d.Name, err)
	}
	return nil
}

func (d Device) Disconnect() error {
	_, err := bus(10*time.Second, "call", "org.bluez", d.Path, "org.bluez.Device1", "Disconnect")
	return err
}

func (d Device) mac() (out [6]byte, err error) {
	m, err := net.ParseMAC(d.Addr)
	if err != nil || len(m) != 6 {
		return out, fmt.Errorf("Adresse %q ungültig", d.Addr)
	}
	return [6]byte(m), nil
}
