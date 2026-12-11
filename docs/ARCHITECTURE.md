# Architekturentwurf

Stand 2026-12-11. Logischer Entwurf, keine implementierte oder endgültig freigegebene technische Architektur.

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

## Offene technische Entscheidungen

Zentraler Host möglichst per LAN am Master. Kandidat: ungenutzte FRITZ!Box 7362 SL mit OpenWrt, abhängig von praktischem Ressourcen-/Durchsatztest. Go, SQLite, lokaler Webserver und OpenWrt procd sind Vorschläge, keine Festlegungen. Ein Windows-Prototyp und Wiederverwendung des früheren Mesh Ping Monitor sind Optionen; alter Code wurde noch nicht geprüft. Deployment, Benachrichtigungen, CI, Datenmodell, Sicherheitsdetails und endgültige Stack-Auswahl folgen nach Discovery.

Herstellerreferenz: [FRITZ! Interfaces](https://fritz.com/en/pages/interfaces). Tatsächliche Unterstützung muss je Gerät/Firmware geprüft werden.
