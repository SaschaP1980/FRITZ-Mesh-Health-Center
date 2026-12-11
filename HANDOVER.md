# Handover – FRITZ!Mesh Health Center

Stand: 2026-12-11
Projektphase: Initialisierung, vor Phase 0
Kanonisches Repository: [SaschaP1980/FRITZ-Mesh-Health-Center](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center), Branch main, privat.

## Bestätigter Ausgangspunkt

- Schwankende Verbindungsqualität und nach Tagen gelegentlich nur durch Neustart des betroffenen Geräts behebbare Störungen; bemerkbar insbesondere bei Streaming oder Video-Calls im OG. Ursache bislang unbewiesen.
- Keine dauerhaft verfügbaren Endgeräte an den Repeatern. Keine permanenten Mess-Clients als Systemvoraussetzung.
- Ziel: präventive Erkennung und möglichst Behebung, bevor Nutzung beeinträchtigt ist. Gezielte Neustarts im konfigurierbaren Zeitfenster oder nach Benutzerbestätigung.

| Gerät | Standort | Vorgelagertes Gerät |
|---|---|---|
| FRITZ!Box 5690 Pro | EG, Wohnzimmer | Mesh Master |
| FRITZ!Repeater 6000 | OG, Ankleidezimmer direkt darüber | 5690 Pro |
| FRITZ!Repeater 6000 | EG, Büro am gegenüberliegenden Hausende | 5690 Pro |
| FRITZ!Repeater 1200 AX | Garage | 5690 Pro |
| FRITZ!Box 7590 | Keller | Repeater 6000 Büro |

Standorte und Parent-Beziehungen sind vom Nutzer bestätigt, nicht durch automatisierte Messung verifiziert. LAN-/WLAN-Verbindungsarten und FRITZ!OS-Versionen noch unbekannt. Die 7362 SL ist ein möglicher Monitoring-Host, nicht Teil der bestätigten aktiven Topologie.

## Was bereits vorliegt

Initiale Projektdokumentation und Ausschlussregeln. Noch kein Quellcode, kein Build, kein Release, keine CI und keine realen Geräteprüfungen. Älteres Projekt FRITZ!Box Mesh Ping Monitor Portable ist eine mögliche Referenz; dessen Quellcode wurde für diese Initialisierung weder importiert noch geprüft.

## Nächster Schritt

Read-only Capability Discovery spezifizieren, dann nach Freigabe implementieren. Prüfen, welche Geräte welche Telemetrie und Durchsatzmessendpunkte tatsächlich anbieten. Neustartfähigkeit zunächst nur über die dokumentierte/advertisierte Schnittstelle erfassen; Ausführung erst in späterer freigegebener Recovery-Phase.

## Offene Punkte und Grenzen

Keine bestätigte Ursache der Degradation, keine empirischen Baselines, keine bestätigten geräteeigenen Durchsatzdienste. Client-Funkstrecken ohne verbundene Clients nicht direkt messbar. Host-/Stack-Entscheidung und verbindliche Grenzwerte offen.

## Einstieg für neue Chats/Agenten

Aktuellen main-Commit lesen, AGENTS.md und REQUIREMENTS.md beachten, ROADMAP und ARCHITECTURE prüfen. Keine alte ZIP-Version oder frühere Chat-Aussage ungeprüft als aktuellen Repository-Stand übernehmen. Nächsten Auftrag gegen offene Punkte abgleichen. Reale Messdaten und Secrets lokal halten.
