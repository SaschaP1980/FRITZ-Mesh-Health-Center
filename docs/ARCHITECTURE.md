# Architekturentwurf

Stand 2026-12-11. Logischer Gesamtentwurf, noch nicht implementiert. Die ausdrücklich freigegebenen Architekturentscheidungen für FMHC-1 stehen unten.

## Bestätigte Ausgangstopologie

```mermaid
flowchart TD
    M["FRITZ!Box 5690 Pro – Wohnzimmer / EG (Mesh Master)"]
    A["FRITZ!Repeater 6000 – Ankleidezimmer / OG"]
    B["FRITZ!Repeater 6000 – Büro / EG"]
    G["FRITZ!Repeater 1200 AX – Garage"]
    K["FRITZ!Box 7590 – Keller"]
    M --- A
    M --- B
    M --- G
    B --- K
```

Alle drei Repeater sind direkt mit dem Master verbunden. Das Ankleidezimmer liegt direkt über dem Wohnzimmer, das Büro am gegenüberliegenden Hausende. Die 7590 hängt am Büro-Repeater. Physische Uplink-Arten (LAN/WLAN) sind noch nicht bestätigt. Keine dauerhaften Endgeräte hinter den Repeatern.

## Logische Komponenten (Vorschlag)

```mermaid
flowchart TD
    D[Device adapters / Capability discovery] --> T[Topology and inventory]
    D --> S[Measurement scheduler / collectors]
    T --> H[Health engine]
    S --> P[Local time-series and event store]
    P --> H
    H --> Q[Diagnostic escalation]
    Q --> S
    H --> R[Recovery policy and queue]
    R --> V[Targeted executor and verification]
    V --> D
    V --> P
    P --> U[Local UI / notifications]
    H --> U
    R --> U
    U --> R
```

- Device adapters: modell-/versionsabhängige Schnittstellen, Capability-Status und Authentifizierung; TR-064 als Kandidat.
- Topologie: stabile lokale Geräteidentität getrennt von IP-Adresse; Parent/Child-Beziehungen, Zeitstempel und Konfidenz.
- Scheduler: leichte kontinuierliche Messungen, bei Anomalien begrenzte Deep Checks; Backpressure, Timeouts und Lastlimits.
- Storage: Rohmesswerte lokal, aggregierte Langzeithistorie; Retention und Ressourcengrenzen konfigurierbar.
- Health Engine: individuelle Baseline, Zeitreihen, Korrelation und nachvollziehbare Hypothesen statt unbelegter Ursachen.
- Recovery: gesonderte Policy und Ausführung; fehlende Evidenz oder Freigabe sperrt Mutation. Persistente Queue, Cooldown und Recovery-Verifikation.
- UI: lokales Dashboard, Topologie, Historie, Diagnose und manuelle Freigabe; keine externe Cloud als Kernvoraussetzung.

## Messkonzept

Aktive Pings zum Master und jedem erreichbaren Gerät, optional lokale/externe Referenzen zur Trennung von LAN- und Internetproblemen. Passive Mesh-Telemetrie ergänzend. Geräteeigene Messdienste nur nach Capability-Nachweis. Ping misst den Pfad zur Management-CPU, nicht automatisch Weiterleitungsleistung. Bei Last und idle gewonnene Daten nicht unkritisch vergleichen.

Illustrative Startparameter (zu kalibrieren): Ping 5 s; Telemetrie 60 s; Uptime/Ereignisse 5 min; Baseline etwa 7 Tage gesunder Daten; anhaltende Auffälligkeit etwa 15 min vor Eskalation. Keine festgelegten produktiven Recovery-Schwellen.

## Fehlerlokalisierung

Gemeinsame Auffälligkeiten von Büro und Keller sprechen für Untersuchung des gemeinsamen Pfads, nicht für einen bewiesenen Defekt des Büro-Repeaters. Nur Keller betroffen: Kellerstrecke/7590 prüfen. Nur OG oder Garage betroffen: jeweiligen Pfad prüfen. Alle lokalen Pfade auffällig: zentrale Ursache oder Messhost prüfen. Nur externe Ziele betroffen: WAN/externe Ursache prüfen. Ergebnisse bleiben Hypothesen bis bestätigt.

## Recovery-Zustände (Vorschlag)

Healthy / Unknown / Suspect / Degraded → Diagnose → Recovery empfohlen → Pending approval/window → Preflight → Executing → Verifying → Recovered / Failed / Unverified / Cancelled.

Policy prüft aktuelle Störung, Ziel, Parent/Child-Auswirkung, Datenfrische, Wartungsfenster oder Benutzerfreigabe, Cooldown und ggf. erkennbare Netzlast. Ein Reboot ist eine Unterbrechung; aktive Calls lassen sich nicht garantiert erkennen. Büro-Recovery kann den Keller mit unterbrechen. Automatischer Master-Reboot standardmäßig ausgeschlossen. Vorher-/Nachher-Evidenz und Audit Trail; keine Wiederholungsschleifen.

## Bestätigte Architekturentscheidungen für FMHC-1

Am 2026-12-11 vom Projektverantwortlichen ausdrücklich freigegeben, dokumentiert in [FMHC-1](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/1):

- Programmiersprache: **Go**.
- Benutzeroberfläche: **lokales Webinterface**.
- Entwicklungsbasis: **eigenständige Neuentwicklung**, keine Übernahme des bestehenden FRITZ!Box Mesh Ping Monitor Portable.

Die Freigabe gilt für den Capability Explorer (Phase 0), nicht automatisch für alle späteren Phasen. Der übrige technische Entwurf bleibt ein Vorschlag. Implementierung von FMHC-1 wurde anschließend am 2026-12-11 ausdrücklich freigegeben; Geräteoperationen bleiben ausgeschlossen.

## Bestätigte technische Detailentscheidungen für FMHC-1

Am 2026-12-11 vom Projektverantwortlichen freigegeben, mit wörtlichem Nachweis in [FMHC-1](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/1) und zugehörigem [Detailplan](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/1#issuecomment-7624874061):

- Go **1.27.5**, exakt versionierte Toolchain. Sicherheitslage vor Umsetzung prüfen; Änderungen an der freigegebenen Version erneut abstimmen.
- Windows x64 (windows/amd64) als erste Zielplattform.
- Portable EXE mit integriertem lokalem Webinterface ohne separate Sprachruntime.
- Semantische Versionierung (MAJOR.MINOR.PATCH), erste Zielversion **v0.1.0** (noch nicht gebaut oder veröffentlicht).
- Modulare Repository-Struktur nach Clean Code, SOLID und pragmatischem DRY.
- GitHub Actions für CI, automatisierte Tests und Release-Qualifikation.
- Reproduzierbare Release-Artefakte als ZIP-Dateien mit SHA-256-Prüfsummen.

Die Detailfreigabe gilt für FMHC-1. Konkrete Modulpfade, Build-Flags, Workflow-Trigger, Dateinamen und weitere Ausführungsdetails des verlinkten Plans bleiben Umsetzungsvorschläge im genehmigten Rahmen. Implementierung/Tests anschließend ausdrücklich freigegeben; technische Veröffentlichung nur nach Qualifikation und geklärter Lizenz; keine Geräteoperationen.

## Offene technische Entscheidungen

Zentraler Host möglichst per LAN am Master. Kandidat: ungenutzte FRITZ!Box 7362 SL mit OpenWrt, abhängig von praktischem Ressourcen-/Durchsatztest. SQLite und OpenWrt procd bleiben Vorschläge für spätere Phasen. Die grundlegende Toolchain, Windows-Zielplattform, Packaging-, Versions- und CI-Strategie für FMHC-1 sind bestätigt; konkrete Implementierungsdetails bleiben auszuarbeiten. Deployment, Benachrichtigungen, Datenmodell, Sicherheitsdetails und endgültige Stack-Auswahl für den Dauerbetrieb bleiben offen.

Herstellerreferenz: [FRITZ! Interfaces](https://fritz.com/en/pages/interfaces). Tatsächliche Unterstützung muss je Gerät/Firmware geprüft werden.

## M02 – Normalisierungsvertrag (FMHC-4, Schema 1)

Nur bereinigte, erfolgreiche M01-Snapshots mit direkt korreliertem Master und unterstütztem Schema werden normalisiert. Geräte-IDs stammen aus der bestehenden lokalen Pseudonymisierungsbasis; nicht über deren Verlust oder Hersteller-ID-Wechsel hinaus garantieren. Logische Interface-ID und Radio-Assoziationsmenge sind getrennt, kein Nachweis physischer Radios. Radio-Metriken werden bei gültigem Kanal-Kontext, gleicher Band-/Geräte-/Radio-Assoziation gruppiert; sonst interfacebezogen. Link-UID bleibt getrennt, Endpunkte geordnet; RX/TX-Spiegelwerte derselben Rate werden zu einer gerichteten Serie, RCPI/RSNI bleiben empfängerbezogen. Einzelbelege bleiben erhalten. Nur konsistente verfügbare Evidenz erzeugt einen Gruppenwert; Konflikte und gemischte Verfügbarkeit sind ausdrücklich ohne Gruppenwert. Null ist ein valider Messwert; fehlend bleibt fehlend. Linkrate ist kein Goodput. Serien-ID basiert auf Scope, Scope-ID, Metrik, Einheit, Richtung und Medium, nicht auf Wert/Zeit. Alle Serien stammen aus dem Hersteller-Snapshot und teilen den tatsächlichen lokalen Abrufzeitpunkt; Geräte-Messzeit und Frische sind unbekannt. Topologie-ID ignoriert Werte, Zeit, Reachability, Firmware und Kanalqualität. Geräte-/Interface-/Link-Änderungen sind Beobachtungsereignisse, kein Offline-/Health-Nachweis. Vergleich ausschließlich zwischen vollständigen, zeitlich geordneten Snapshots gleichen Masters, Schemas und gleicher Konfigurationsrevision; bei Fehlabruf, Revision/Quelle oder Neustart neue Baseline. Letzter Snapshot im RAM, kein M03-Storage. Separater lokaler Token-/Run-ID-geschützter Export, kein zusätzliches Geräte-IO. Vorhandener Diagnoseexport unverändert.
