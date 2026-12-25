<div align="center">

<img src="docs/img/banner.png" alt="gear: configure keyboard, mouse, lighting, and headphones from the terminal" width="1000">

[**Setup ↓**](#setup) · [**Commands ↓**](#commands) · [**Keybindings ↓**](#keybindings)

<p>
  <img src="https://img.shields.io/badge/Go-0e1521?style=flat-square&logo=go&logoColor=white" alt="Go">
  <img src="https://img.shields.io/badge/Bubble%20Tea-0e1521?style=flat-square" alt="Bubble Tea">
  <img src="https://img.shields.io/badge/Linux-0e1521?style=flat-square&logo=linux&logoColor=white" alt="Linux">
  <img src="https://img.shields.io/badge/Bluetooth-0e1521?style=flat-square&logo=bluetooth&logoColor=white" alt="Bluetooth">
</p>

</div>

A terminal dashboard for my peripherals: keyboard, mouse, PC lighting, AirPods, and USB drives in one place,
without vendor web tools. Everything works in the TUI or as a single command—handy for hotkeys.
Formerly called `atk`.

<p align="center">
  <img src="docs/img/start.png" alt="Home screen showing all sections and current device status" width="880">
</p>

<p align="center">
  <img src="docs/img/licht.png" width="49%" alt="Lighting: keyboard effects, colors, and brightness">
  <img src="docs/img/ausloesung.png" width="49%" alt="Actuation: per-key actuation point and Rapid Trigger">
</p>

<p align="center">
  <img src="docs/img/maus.png" width="49%" alt="Mouse: polling rate, sensor, DPI stages, and buttons">
  <img src="docs/img/presets.png" width="49%" alt="Presets with a preview of what will change">
</p>

<p align="center">
  <img src="docs/img/szenen.png" width="49%" alt="Scenes: switch keyboard, mouse, PC lighting, and headphones together">
</p>

The screenshots show sample values.

## Features

- **Overview** with all devices, volume, and temperatures on a single page
- **Scenes** switch keyboard, mouse, PC lighting, and headphones together
- **Lighting** with effects, color themes, and custom per-key colors
- **Actuation point and Rapid Trigger** per key or for multiple keys at once
- **Key remapping** for the keyboard, including the Fn layer
- **Mouse:** DPI stages, polling rate, lift-off distance, debounce time, sleep timeout, Motion Sync, and buttons
- **SOCD** for A and D toggled with a single key
- **12 presets** for gaming, typing, coding, and more, for any connected keyboard. DPI and Win lock stay as they are unless you opt in
- **PC lighting** on ASUS motherboards, optionally matching your wallpaper accent color
- **AirPods** connect, check battery, and switch noise control modes
- **USB sticks and SD cards** mount and safely eject (nothing is ever formatted)
- **Profiles and backups** for keyboard and mouse, plus undo for recent changes

## Supported Devices

| Device | Support |
|---|---|
| ATK RS6 Plus (`373b:120f`) | full keyboard support |
| ATK Fierce X on 8K dongle (`373b:101b`) | full mouse support |
| MCHOSE Ace 68 GT | lighting, actuation point, Rapid Trigger, remapping, polling rate, SOCD, Win lock, presets |
| MCHOSE A7 V2 Ultra and L7 Pro | battery, DPI, polling rate |
| ASUS motherboard with Aura (`0b05:1939`) | color, effect, brightness |
| AirPods | connection, battery, noise control mode |

The motherboard and MCHOSE devices only appear on the home screen when connected.

## Setup

You need Linux with systemd and [Go](https://go.dev) ≥ 1.27. Drives require `udisks2`; AirPods require BlueZ.

```bash
gh repo clone xyzleonn/gear
cd gear
go build -o ~/.local/bin/gear .
sudo install -m 644 udev/70-atk.rules /etc/udev/rules.d/
sudo udevadm control --reload
```

Unplug and replug your devices once, then launch `gear`. The udev rule only exposes the configuration interfaces, not the ones that carry keystrokes.

Pair your AirPods in your Bluetooth settings first. To keep the old command working:
`ln -sf gear ~/.local/bin/atk`.

## Commands

| Command | Action |
|---|---|
| `gear` | open the TUI |
| `gear status` | show keyboard and mouse with their current values |
| `gear scene gaming` | activate a scene |
| `gear preset fps +dpi` | apply a preset, including DPI (`+win` and `+socd` work the same way) |
| `gear theme Vaporwave` | set the keyboard color theme |
| `gear light color ff0044` | set the keyboard to a solid color |
| `gear socd toggle --notify` | toggle SOCD with a notification |
| `gear mouse dpi 800` | set DPI for the active stage |
| `gear board color ffb46b` | set the PC lighting color |
| `gear pods mode anc` | switch AirPods noise control mode |
| `gear drives eject NAME` | safely eject a drive |
| `gear profile save NAME` | save the current state as a profile |
| `gear backup` | back up keyboard and mouse (restore with `gear restore FILE`) |

Run `gear help` for the full list. Without arguments, `scene`, `preset`, `theme`, and `profile` list available options.

## Keybindings

| Key | Action |
|---|---|
| `Tab`, `1` to `8` | switch section |
| `Esc` | return to home screen |
| `s` | toggle SOCD for A and D |
| `u` | undo the last change |
| `Space` | select key (mouse drag also works) |
| `a` / `w` | select all keys / WASD |
| `F5` | re-read devices |
| `?` | show all keybindings |
| `q` | quit |

Mouse clicks work everywhere. Changes are sent to the devices immediately and saved on-device.

## SOCD in CS2

**SOCD is banned on official CS2 servers.** The `fps` preset turns it off for that reason; pass `+socd` to keep it on. While SOCD is enabled, the RS6 Plus locks actuation point and Rapid Trigger on A and D.

## Files

Everything lives in `~/.config/gear`: profiles, backups, and scenes in `szenen.json`. On first launch, existing files are copied from `~/.config/atk`.

## Limitations

- Firmware updates, bootloader mode, and factory resets are intentionally excluded.
- Lighting, actuation, remapping, and extras show the connected keyboard. If both are connected, they show the RS6 Plus and the Ace 68 GT appears under MCHOSE. Profiles do not save the Ace yet.
- On the Ace 68 GT, gear only toggles SOCD for A and D on or off; the mode itself is set in the MCHOSE software.
- MCHOSE mice are not included in presets or scenes, and profiles / `gear backup` do not cover MCHOSE devices.
- On MCHOSE devices, only the active slot is modified; gear reads it back afterward to verify.
- Over USB 3, Linux powers down the Ace 68 GT without the udev rule because it advertises 2000 mA.
- The accent color is read from my own desktop config (`~/.local/state/rice/colors.json`).

## Development

```bash
go test ./...                                    # without hardware
go test -tags hardware -v .                      # on RS6 Plus and Fierce X
go test -tags hardware -v ./internal/mchose      # on MCHOSE devices
go test -tags hardware -v -run Hardware ./internal/preset   # preset test on Ace 68 GT
```

Hardware tests restore everything when they finish. The RS6 Plus reboots twice during testing.

## Credits

The AirPods protocol follows [LibrePods](https://github.com/kavishdevar/librepods). MCHOSE details come from
[mouse-protocol](https://github.com/OpenMouse-Project/mouse-protocol),
[mchose](https://github.com/commitandpray67/mchose), and the manufacturer's web tool.
