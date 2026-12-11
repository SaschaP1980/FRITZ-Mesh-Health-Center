# Handover – FRITZ!Mesh Health Center

Stand: 2026-12-11
Projektphase: Phase 0 – Planung, vor Implementierung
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

## Aktive Arbeit / Resume-Index

- Einstieg für jeden Chat: [docs/INITIAL_PROMPT.md](docs/INITIAL_PROMPT.md).
- Planungs-Issue: [FMHC-1](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/1) (Backlog, keine Implementierungsfreigabe); [technische Spezifikation](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/1#issuecomment-7624691132).
- Architektur für FMHC-1 freigegeben: Go, lokales Webinterface, eigenständige Neuentwicklung ohne Übernahme des früheren Mesh Ping Monitor. Siehe Issue-Body und ARCHITECTURE.md.
- Technische Details freigegeben: Go 1.27.5 exakt, Windows x64, portable EXE mit integriertem Webinterface ohne separate Sprachruntime, SemVer (Ziel v0.1.0), modulare Repository-Struktur nach Clean Code/SOLID/pragmatischem DRY, GitHub Actions für CI/Tests/Release-Qualifikation, reproduzierbare ZIP-Artefakte mit SHA-256. Wörtlicher Freigabenachweis im Issue-Body; [Detailplan](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/1#issuecomment-7624874061).
- Aktives Implementierungs-Issue: keines.
- Work-Branch / Rolling Comment / Checkpoint / Actions-Run: keiner für aktive Implementierung bekannt; bei Bootstrap direkt prüfen.
- Nächste Aktion: Ausdrückliche Implementierungs-/Build-Freigabe für FMHC-1 abwarten; danach als Issue-backed Work-Path beginnen, Verfügbarkeit/Sicherheitslage der gepinnten Toolchain prüfen und genehmigten Rahmen in konkrete Implementierungsschritte übersetzen. Keine eigenmächtige Implementierung.
- Bei künftig aktivem Issue hier Issue-URL und Ledger-Link sowie Projektphase erfassen; laufende Details ausschließlich im Rolling Comment/Archiv und Git-Checkpoints, keine Heartbeat-Commits.

## Was bereits vorliegt

Initiale Projektdokumentation, Ausschlussregeln sowie adaptierte Entwicklungs-/GitHub-/Release-/Reporting-Verträge mit Single Entry Point und Rolling-Comment-Template. Manueller Archive-first-Prozess definiert, noch nicht praktisch an einem Issue getestet; kein automatisierter Ledger-Writer. Noch kein Quellcode, kein Build, kein Release, keine CI und keine realen Geräteprüfungen. FMHC-1 wird eigenständig neu entwickelt; alter Ping-Monitor-Code wurde weder importiert noch geprüft.

## Nächster Schritt

Read-only Capability Discovery (FMHC-1) ist spezifiziert; die drei grundlegenden Architekturentscheidungen und sieben technischen Detailentscheidungen sind freigegeben. Noch nicht bauen; ausdrückliche Implementierungsfreigabe abwarten. Zielversion v0.1.0 ist nicht veröffentlicht. Prüfen, welche Geräte welche Telemetrie und Durchsatzmessendpunkte tatsächlich anbieten. Neustartfähigkeit zunächst nur über die dokumentierte/advertisierte Schnittstelle erfassen; Ausführung erst in späterer freigegebener Recovery-Phase.

## Offene Punkte und Grenzen

Keine bestätigte Ursache der Degradation, keine empirischen Baselines, keine bestätigten geräteeigenen Durchsatzdienste. Client-Funkstrecken ohne verbundene Clients nicht direkt messbar. Host-/Stack-Entscheidung für den Dauerbetrieb, konkrete Ausführungsdetails (z. B. Workflow-Trigger, Build-Flags, Modulpfade), Lizenz, tatsächliche Toolchain-/Runner-Verfügbarkeit, Reproduzierbarkeit und verbindliche Grenzwerte offen.

## Einstieg für neue Chats/Agenten

Ausschließlich über INITIAL_PROMPT.md bootstrappen, Pflichtlektüre und aktuelle Issue-/Ref-/CI-Evidenz gemäß dortigem Gate rekonstruieren. Keine alte ZIP-Version oder frühere Chat-Aussage ungeprüft als aktuellen Repository-Stand übernehmen. Nächsten Auftrag gegen offene Punkte abgleichen. Reale Messdaten und Secrets lokal halten.
