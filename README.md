<div align="center">

<img src="docs/img/banner.png" alt="gear: Tastatur, Maus, Licht und Kopfhörer im Terminal einstellen" width="1000">

[**Einrichten ↓**](#einrichten) · [**Befehle ↓**](#befehle) · [**Tasten ↓**](#tasten)

<p>
  <img src="https://img.shields.io/badge/Go-0e1521?style=flat-square&logo=go&logoColor=white" alt="Go">
  <img src="https://img.shields.io/badge/Bubble%20Tea-0e1521?style=flat-square" alt="Bubble Tea">
  <img src="https://img.shields.io/badge/Linux-0e1521?style=flat-square&logo=linux&logoColor=white" alt="Linux">
  <img src="https://img.shields.io/badge/Bluetooth-0e1521?style=flat-square&logo=bluetooth&logoColor=white" alt="Bluetooth">
</p>

</div>

Ein Terminal-Dashboard für meine Geräte: Tastatur, Maus, PC-Licht, AirPods und USB-Laufwerke an einem Ort,
ohne Web-Tools der Hersteller. Alles geht in der Oberfläche oder als einzelner Befehl, zum Beispiel für
einen Hotkey. Früher hieß es `atk`.

<p align="center">
  <img src="docs/img/start.png" alt="Startseite mit allen Bereichen und dem Stand der Geräte" width="880">
</p>

<p align="center">
  <img src="docs/img/licht.png" width="49%" alt="Licht: Effekte, Farben und Helligkeit der Tastatur">
  <img src="docs/img/ausloesung.png" width="49%" alt="Auslösung: Auslösepunkt und Rapid Trigger je Taste">
</p>

<p align="center">
  <img src="docs/img/maus.png" width="49%" alt="Maus: Abtastrate, Sensor, DPI-Stufen und Tasten">
  <img src="docs/img/presets.png" width="49%" alt="Presets mit Vorschau, was sich ändert">
</p>

<p align="center">
  <img src="docs/img/szenen.png" width="49%" alt="Szenen: Tastatur, Maus, PC-Licht und Kopfhörer zusammen umstellen">
</p>

Die Bilder zeigen Beispielwerte.

## Was es kann

- **Übersicht** mit allen Geräten, Lautstärke und Temperaturen auf einer Seite
- **Szenen** stellen Tastatur, Maus, PC-Licht und Kopfhörer zusammen um
- **Licht** mit Effekten, Farbthemen und eigenen Farben für einzelne Tasten
- **Auslösepunkt und Rapid Trigger** für jede Taste einzeln oder für mehrere zusammen
- **Belegung** der Tastatur ändern, auch auf der Fn-Ebene
- **Maus:** DPI-Stufen, Abtastrate, Lift-off, Entprellzeit, Schlafzeit, Motion Sync und Tasten
- **SOCD** für A und D mit einer Taste an oder aus
- **12 Presets** für Spiele, Schreiben, Programmieren und mehr, für jede angesteckte Tastatur. DPI und Win-Sperre bleiben dabei, wie sie sind,
  außer du willst es anders
- **PC-Licht** am ASUS-Mainboard, auf Wunsch in der Akzentfarbe des Wallpapers
- **AirPods** verbinden, Akku ansehen und Geräuschmodus wechseln
- **USB-Sticks und Speicherkarten** einhängen und sicher auswerfen, formatiert wird nichts
- **Profile und Sicherungen** für Tastatur und Maus, dazu Rückgängig für die letzten Änderungen

## Geräte

| Gerät | Was geht |
|---|---|
| ATK RS6 Plus (`373b:120f`) | alles für die Tastatur |
| ATK Fierce X am 8K-Dongle (`373b:101b`) | alles für die Maus |
| MCHOSE Ace 68 GT | Licht, Auslösepunkt, Rapid Trigger, Belegung, Abtastrate, SOCD, Win-Sperre, Presets |
| MCHOSE A7 V2 Ultra und L7 Pro | Akku, DPI, Abtastrate |
| ASUS-Mainboard mit Aura (`0b05:1939`) | Farbe, Effekt, Helligkeit |
| AirPods | Verbindung, Akku, Geräuschmodus |

Mainboard und MCHOSE stehen nur auf der Startseite, wenn sie da sind.

## Einrichten

Du brauchst Linux mit systemd und [Go](https://go.dev) ≥ 1.27. Die Laufwerke brauchen `udisks2`, die AirPods BlueZ.

```bash
gh repo clone xyzleonn/gear
cd gear
go build -o ~/.local/bin/gear .
sudo install -m 644 udev/70-atk.rules /etc/udev/rules.d/
sudo udevadm control --reload
```

Danach die Geräte einmal ab- und wieder anstecken und `gear` starten. Die udev-Regel gibt nur die
Schnittstellen zum Einstellen frei, nicht die, über die Tastendrücke laufen.

AirPods koppelst du vorher in den Bluetooth-Einstellungen. Soll der alte Befehl weiter gehen:
`ln -sf gear ~/.local/bin/atk`.

## Befehle

| Befehl | Aktion |
|---|---|
| `gear` | Oberfläche öffnen |
| `gear status` | Tastatur und Maus mit ihren Werten anzeigen |
| `gear scene gaming` | Szene einschalten |
| `gear preset fps +dpi` | Preset anwenden, hier auch mit DPI (`+win` und `+socd` gehen genauso) |
| `gear theme Vaporwave` | Farbthema der Tastatur setzen |
| `gear light color ff0044` | Tastatur einfarbig färben |
| `gear socd toggle --notify` | SOCD umschalten, mit Meldung |
| `gear mouse dpi 800` | DPI der aktiven Stufe setzen |
| `gear board color ffb46b` | PC-Licht färben |
| `gear pods mode anc` | Geräuschmodus der AirPods wechseln |
| `gear drives eject NAME` | Laufwerk sicher auswerfen |
| `gear profile save NAME` | aktuellen Stand als Profil speichern |
| `gear backup` | Tastatur und Maus sichern, zurück mit `gear restore DATEI` |

`gear help` zeigt alle. Ohne weitere Angabe listen `scene`, `preset`, `theme` und `profile`, was es gibt.

## Tasten

| Taste | Aktion |
|---|---|
| `Tab`, `1` bis `8` | Bereich wechseln |
| `Esc` | zur Startseite |
| `s` | SOCD für A und D umschalten |
| `u` | letzte Änderung zurücknehmen |
| `Leertaste` | Taste markieren, mit der Maus auch durch Ziehen |
| `a` / `w` | alle Tasten / WASD auswählen |
| `F5` | Geräte neu lesen |
| `?` | alle Tasten anzeigen |
| `q` | beenden |

Mausklicks gehen überall. Änderungen gehen sofort an die Geräte und bleiben dort gespeichert.

## SOCD in CS2

**In CS2 ist SOCD auf offiziellen Servern verboten.** Das Preset `fps` schaltet es deshalb aus, mit `+socd`
bleibt es an. Solange es an ist, sperrt die RS6 Plus Auslösepunkt und Rapid Trigger von A und D.

## Dateien

Alles liegt in `~/.config/gear`: Profile, Sicherungen und die Szenen in `szenen.json`. Aus `~/.config/atk`
wird beim ersten Start kopiert.

## Grenzen

- Firmware-Updates, Bootloader und Werksreset sind absichtlich nicht dabei.
- Licht, Auslösung, Belegung und Extras zeigen die angesteckte Tastatur. Sind beide da, zeigen sie die RS6 Plus, die Ace 68 GT steht unter MCHOSE. Profile speichern die Ace noch nicht.
- An der Ace 68 GT schaltet gear SOCD für A und D nur an und aus. Der Modus kommt aus der MCHOSE-Software.
- Die MCHOSE-Mäuse sind bei Presets und Szenen nicht dabei, Profile und `gear backup` umfassen kein MCHOSE-Gerät.
- Bei MCHOSE wird nur der aktive Speicherplatz geändert, danach liest gear zur Kontrolle zurück.
- An USB 3 schaltet Linux die Ace 68 GT ohne die udev-Regel ab, weil sie 2000 mA anmeldet.
- Die Akzentfarbe kommt aus meinen eigenen Desktop-Configs (`~/.local/state/rice/colors.json`).

## Entwicklung

```bash
go test ./...                                    # ohne Geräte
go test -tags hardware -v .                      # an RS6 Plus und Fierce X
go test -tags hardware -v ./internal/mchose      # an MCHOSE-Geräten
go test -tags hardware -v -run Hardware ./internal/preset   # Preset an der Ace 68 GT
```

Die Tests am Gerät stellen danach alles zurück. Die RS6 Plus startet dabei zweimal neu.

## Quellen

Das AirPods-Protokoll folgt [LibrePods](https://github.com/kavishdevar/librepods). Die Fakten zu MCHOSE kommen
aus [mouse-protocol](https://github.com/OpenMouse-Project/mouse-protocol),
[mchose](https://github.com/commitandpray67/mchose) und dem Web-Tool des Herstellers.
