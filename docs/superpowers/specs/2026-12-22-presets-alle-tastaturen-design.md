# Presets für alle Tastaturen

**Ziel:** Ein Preset stellt jede angesteckte Tastatur um, also ATK RS6 Plus und MCHOSE Ace 68 GT,
in der Oberfläche, mit `gear preset` und in Szenen. Bisher ging nur die RS6 Plus.

**Nicht dabei:** MCHOSE-Mäuse, Abtastrate der Tastatur, SOCD-Modus der Ace, Farbthemen, Profile, `gear backup`.

## Verhalten

- Fehlt eine Tastatur, ist das kein Fehler, solange die andere da ist. Eine angesteckte, die nicht
  antwortet, wird gemeldet. Ohne Tastatur bleibt die Meldung wie bisher.
- Auslösepunkt und Rapid Trigger: gleiche Werte, umgerechnet von Tausendsteln in Hundertstel mm.
- Licht der Ace: Farben je Taste wie an der RS6 Plus (Effekt 0), „Film und Nacht“ Helligkeit 0.
- SOCD für A und D: `s` und `gear socd` schalten beide Tastaturen. Ist es irgendwo an, geht es überall aus.
- Win-Sperre der Ace: auf der MCHOSE-Seite, mit `gear mchose winlock` und in Presets mit `+win`.
- Die obere Leiste nennt nur Geräte, die angeschlossen sind und antworten.
- `u` nimmt beide Tastaturen zusammen zurück.

## Ansätze

1. **Gemeinsame Liste, jede Tastatur übersetzt (gewählt):** eine Quelle, Szenen gehen ohne Änderung mit.
2. Eigene Presets für die Ace: genauer abstimmbar, aber doppelt zu pflegen.

## Technik

Die Tastenplätze der Ace stammen aus `keymap0` der Rohsicherung `mchose-ace68gt-roh.json`; sie passen zu
den bekannten WASD-Plätzen. Die Beschriftungen sind dieselben wie in `keyboard.Layout`.
Test am Gerät: ein Preset anwenden, zurücklesen, alten Stand wiederherstellen.

Protokoll der Ace, aus dem Web-Treiber von MCHOSE und am Gerät geprüft (Schreiben ist immer Lesen + 1):

| Lesen | Inhalt | Adresse |
|---|---|---|
| `08` | Belegung, 3 Byte je Taste | 512 × (4 × Speicherplatz + Ebene) |
| `a4` | Tastenpaare, 6 Byte je Eintrag | 256 × Speicherplatz |
| `0a` | Farben, 3 Byte je Taste | 512 × Speicherplatz |

SOCD: Taste = `94`, Eintrag, Platz des Partners. Win-Sperre: Einstellungen Byte 6, Bit 0. Fragt die
MCHOSE-Software gleichzeitig ab, gehen Befehle verloren; gear wiederholt sie.
