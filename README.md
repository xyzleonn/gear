# gear

Terminal-Dashboard für meine Geräte. Hieß früher `atk`, der alte Befehl geht weiter. Bisher: die ATK RS6 Plus (`373b:120f`) und die ATK Fierce X am 8K-Dongle (`373b:101b`).

    go build -o ~/.local/bin/gear . && ln -sf gear ~/.local/bin/atk
    sudo install -m 644 udev/70-atk.rules /etc/udev/rules.d/   # einmalig

`gear` öffnet die Startseite, `gear help` zeigt die Kurzbefehle.

Bereiche: Licht, Auslösung (Auslösepunkt, Rapid Trigger), Belegung (auch Fn-Ebene), Maus, Extras, Presets, Profile.
Szenen: `gear scene gaming` stellt Tastatur, Maus, PC-Licht und Kopfhörer zusammen um (`~/.config/gear/szenen.json`). Auf Wunsch folgt das PC-Licht der Akzentfarbe des Wallpapers.
Übersicht: alle Geräte, Lautstärke und Temperaturen auf einer Seite.
Kopfhörer (über die Startseite): AirPods verbinden, Akku, Geräuschmodus. Koppeln geht über die Bluetooth-Einstellungen. Protokoll nach [LibrePods](https://github.com/kavishdevar/librepods).
Laufwerke (über die Startseite): USB-Sticks und Speicherkarten einhängen und sicher auswerfen, über `udisks2`. Formatiert wird nichts.
Board: Licht am ASUS-Mainboard (Aura, `0b05:1939`), nur wenn vorhanden.
`s` schaltet SOCD in jedem Bereich um, `u` nimmt Änderungen zurück, `?` zeigt alle Tasten. Mausklicks und Ziehen gehen auch.

    gear preset fps +dpi       # auch: shooter moba mmo rts rhythm racing typing coding design eco night
    gear theme Vaporwave

Presets lassen DPI und Win-Sperre in Ruhe, außer mit `+dpi` und `+win`.

## SOCD für A und D

    gear socd toggle --notify     # aus oder mit dem letzten Modus wieder an, gut als Hotkey
    gear socd off|on|last|a|d|neutral

In CS2 auf offiziellen Servern verboten. Das Preset `fps` schaltet es deshalb aus (`+socd` lässt es an).
Solange es an ist, sperrt die Tastatur Auslösepunkt und Rapid Trigger beider Tasten.

Profile und Sicherungen liegen in `~/.config/gear`. Aus `~/.config/atk` werden sie beim ersten Start kopiert.

Tests ohne Geräte: `go test ./...`
Tests am Gerät, stellen danach alles zurück: `go test -tags hardware -v .` (die Tastatur startet dabei zweimal neu)

Firmware-Update, Bootloader und Werksreset sind absichtlich nicht enthalten.
