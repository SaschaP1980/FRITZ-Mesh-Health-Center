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

## M03 – lokaler Historienvertrag (FMHC-5, Schema 1)

Eigenständiges Journal unter `FMHC/history-v1` im bestehenden Benutzer-Konfigurationsordner, nicht neben der EXE. Nur serverseitig bereinigte normalisierte M02-Batches (inkl. unverfügbarer Snapshots als Lücken und beobachteter Ereignisse), keine Rohantworten, Zugangsdaten, IP/MAC oder Profilrevisionen. Telemetrie ist pseudonymisiert, aber nicht anonym; Benutzerverzeichnis/OS-Rechte, keine zusätzliche DPAPI-Verschlüsselung für Messdaten. Keine Historienübertragung, kein Import, keine Profilmutation. Das Vergessen der Einrichtung entfernt die getrennte Historie nicht. Kein zusätzlicher Polling-Lauf.

Ein gzip-komprimiertes, unveränderliches JSON-Envelope pro Run-ID, Payload-Version und SHA-256 über Payload (Korruptionserkennung, kein Schutz gegen gleichberechtigten lokalen Angreifer). Prozessübergreifende exklusive OS-Dateisperre ohne stale Lease, Temp-Datei, File.Sync, Rename; auf Unix Directory.Sync, auf Windows keine portable Directory-fsync-Garantie. Prozessabbruch vor Rename hinterlässt nur reservierte uncommitted Temp-Datei, die nach vollständiger Prüfung des Altbestands entfernt wird; kein stilles Reparieren oder Löschen inkompatibler/beschädigter Records. Schreib-/Retention-/Schema-/Sperrfehler sind im Dashboard sichtbar; M02-Ausgabe bleibt nutzbar. Upgrade von M02: neuer leerer Ordner; älterer Build ignoriert ihn. Neustart lädt verifizierte Historie, M02-Vergleich beginnt weiterhin mit neuer RAM-Baseline. Keine Ereignisse über Prozesslücken erfunden.

Vorläufige Engineering-Defaults: 30 Tage, 10.000 Records, 128 MiB komprimierte Nutzdateien, jeweils älteste (lokaler Speicherzeitpunkt UTC) zuerst bei Öffnen und erfolgreichem Commit; max. 2 MiB unkomprimiert/256 KiB komprimiert je Record. Bei Bereinigungsfehler weitere Writes blockiert, maximal ein zusätzlicher Record. Keine garantierte Haltbarkeit bei Stromausfall oder manipulierter Uhr. Begrenzter expliziter JSON-Export (jüngste 20 Records, max. 8 MiB, Truncated-Indikator) hinter bestehender Loopback-/Token-Grenze; nicht von aktueller Run-ID abhängig, nach Neustart verfügbar. Keine automatische Aufbewahrungs-/Datenbankmigration, keine finalen Dauerbetriebs-Performance- oder Policy-Entscheidungen; M04/M08 empirisch prüfen.

## PAL – Platform Abstraction Layer (FMHC-6)

CredentialProtector (Protect/Unprotect/Info) separates the profile schema and persistence from host protection. Windows uses the unchanged current-user DPAPI calls and setup-v1.dpapi/setup-v2.dpapi names; no migration or plaintext fallback. Unsupported providers are fail-closed. A concrete OpenWrt secure credential backend requires an explicit threat model and key storage decision. ICMPProvider exposes a bounded echo; Windows uses the existing native API, Linux uses fixed-argument host ping (iputils/BusyBox, no shell) with timeout, output cap and conservative outcome parsing. Other platforms remain unavailable. Linux/MIPS softfloat cross-compilation is a compile gate, not hardware/runtime qualification. Platform data directory (optional absolute --data-dir), lifecycle (Unix SIGTERM), browser launcher and socket error classification are encapsulated; default Windows paths and file-locking implementations are unchanged. Existing loopback security is unchanged. OpenWrt headless runtime, secure remote UI, procd service, filesystem/RAM/CPU and secure credential backend are separate follow-up scope.

## M04 – Monitoring-Lifecycle (FMHC-7)

Explizit bestätigte, nicht persistierte Monitoring-Session auf dem serverseitig geschützten V2-Profil. Der Server besitzt genau einen Run-Owner, einschließlich Intervallpausen; manuelle Messungen, Profilmutation und Zertifikat-Beobachtung sind währenddessen gesperrt. Erste Master-Telemetrie sofort, anschließend 1–60 Minuten Pause nach Zyklusende (Vorschlag 5 Minuten, keine automatische Startpolicy); monotone Go-Timer, keine Queue, kein Catch-up oder unmittelbarer Retry. Browser unabhängig, kein Neustart-Autostart. Stop und Prozess-Shutdown canceln Wartezeit und laufende Operationen, Owner wird erst nach Rückkehr des Workers freigegeben. Konfigurationsrevision und History-Bereitschaft je Zyklus erneut prüfen. Collector und Datenmodell unverändert; jede Master-Messung mit eigener Run-ID, M03 schreibt vollständige Snapshots bzw. Datenlücken; Speicherfehler hält Session an. Diagnosebericht kennzeichnet explizite Session-Autorisierung, bisheriges Historienformat bleibt unverändert. Neue Session bzw. Stop setzt nur die RAM-Vergleichsbaseline zurück, nicht die Historie.

Optional und standardmäßig aus: nach vollständiger Master-Telemetrie und erfolgreichem Speichern ein gespeichertes Nicht-Master-Ziel in Rotation, vorhandener begrenzter ICMP-Test ohne Credentials (10 Pakete). Managementpfad und physische Identität bleiben unverifiziert. Nur letzter ICMP-Nachweis und Sessionzähler im RAM; keine dauerhafte Probe-Serie ohne Schemaentscheidung. Keine neue Device-Discovery, automatische Durchsatzmessung, Health-Bewertung, Recovery, Dienstaktivierung, Trust-Änderung oder LAN-Listener. Zeitbudgets je Collector/Probe max. 35 s, realer Geräteabruf respektiert Context; gespeicherte Historie unverändert und nach Stop bzw. zwischen Zyklen exportierbar. Hersteller-Messzeit und Langzeit-/Ressourcenqualifikation bleiben offen.

Terminale Authentifizierungs-, Pin-/Zertifikats- und Identitäts-/Allowlist-Fehler beenden nach Protokollierung der Datenlücke die Session, statt periodisch ungültige Credentials oder Trust-Zustände zu wiederholen. Transiente Transport-/Snapshot-Ausfälle warten das volle Intervall ab. Fehlerklasse aus bereinigtem Report, kein ungeprüfter Freitext.

## M05 – Zertifikatsvertrauen (FMHC-8)

Geschützte V2-Einstellung: fehlend/manuell = bisherige bestätigte Pins oder reguläre PKI; automatische Annahme ausschließlich nach expliziter Risiko-Bestätigung. Keine Geräteabfrage bei Policy-Wechsel/Start der Anwendung. Nur ausgewählte gespeicherte HTTPS-TR-064-Endpunkte; credential-freie begrenzte Beobachtung vor Transport, DER-Leaf SHA-256 und Gültigkeit. Guard gegen geänderte Revision, Endpunkt, Policy, Stop; erst persistieren, dann exakt gepinnten Transport öffnen. Keine globale TLS-Deaktivierung, keine neue Zielauswahl, kein Retry bei erneutem Zertifikatswechsel. Bestehende bestätigte Pins bei unveränderter Beobachtung behalten Herkunft. Automatisch akzeptierte Pins werden beim Wechsel zu manuell als pending_manual markiert und sperren geschützten Zugriff bis unabhängiger Bestätigung auch bei gleichem Pin. Max. 64 lokale Ereignisse (Zeit, Geräte-ID, Aktion), keine Rohpins im bereinigten Export. Revision wird bei automatischer Änderung fortgeschrieben; Scheduler übernimmt sie ausschließlich im selben Worker. Zielstatus korreliert per Run-Scope, keine physische Identitätsbehauptung, keine dauerhaft gespeicherte ICMP-/Health-Bewertung. V2 additiv: ältere EXE mit strict Decoder kann nach neuen Feldern nicht lesen; keine Rückmigration, V1 und Historie unverändert. Automatik toleriert auch fremde Zertifikate im LAN, keine unabhängige Identitätsgarantie oder Recovery-Rechte.

## M06 – beobachtende Health Engine (FMHC-9, Ausgabeschema 1)

Reiner Core in internal/health; konsumiert nur normalisierte, erfolgreich gespeicherte M02/M03-Batches aus bestehendem begrenztem Export (20 Records / 8 MiB), keine weiteren Dateien, Geräte-IO oder Abhängigkeiten. Server rekonstruiert beim Start und aktualisiert nach durablem Append unter vorhandener Run-Synchronisation den Cache; Statusabfragen lesen nur den Cache und berechnen lokales Abrufalter. Speicherfehler, nicht passende letzte Run-ID, Lücken oder veraltete/zeitlich ungeordnete Daten liefern keine aktuelle positive Bewertung. Status lokal hinter vorhandener Loopback-/Token-Grenze. M02/M03-Schema, M04-Scheduler, M05-Trust-Gates unverändert. Kein Recovery-/Eskalations-Executor.

Vergleichskette endet bei M02 PreviousRunID-/ComparisonStatus-Grenze, Wechsel von Master, Schema, Quelle, Topologie, Firmware oder beobachtetem Kanalkontext, ungültigem/nicht verfügbarer Snapshot, ungeordneter Zeit oder Abrufabstand > Monitoringpause plus 75 s (35 s Collector + 35 s Probe + 5 s Puffer; bei unbekannter Pause 300 s). Konservative globale Segmentierung; nach Neustart/Stop neuer M02-Vergleich, keine Vermischung unbekannter Konfigurationsrevisionen. Historische Ansicht nach Neustart wird aus der letzten gespeicherten Kette berechnet, nie als Live-Status. Kein dauerhafter Health-Store, keine Datenmigration. Frische des Abrufs nicht gleich Hersteller-Messzeit.

Je stabiler gerichteter Link-Serie und Einheit nur zusammenhängende finite normalisierte verified_read-Werte mit reported/consistent_shared_evidence, ohne Duplikate oder widersprüchliche Gruppen; mindestens fünf ältere Samples, drei jüngste nicht in eigener Referenz. Median, MAD, experimentelle Grenze Median − 3 MAD. Drei Werte unter Grenze und MAD > 0: persistente skalierte Abweichung. Null-MAD, einzelner Wert oder abnehmender Dreiertrend bleiben Beobachtungshinweise. Persistente Rate und RCPI oder RSNI derselben Richtung im selben Fenster: korrelierte Abweichung, nicht bewiesene Nutzerbeeinträchtigung. Signalmetriken eine Familie, Linkrate keine Nutzdatenrate. Fehlende Werte/Teilabdeckung explizit; kein Healthy-Zustand, kein numerischer Health-Score. Kanalauslastung nur Kontext, unbekannte Last und Messhost-/Weiterleitungseinflüsse bleiben offen.

Geräteansicht gruppiert direkte Parent-Links (einzelne Link-IDs bleiben getrennt); bei eindeutig gemeldeter vollständiger Parent-Kette vorgelagerte Hinweise, keine Weitergabe eines Defektzustands. Mehrere korrelierte Links können gemeinsamen Einfluss haben, keine Ursachenfeststellung. Kein Fusionieren des nur letzten rotierenden ICMP-RAM-Nachweises in eine vermeintliche Historienserie. Minimaler Statusnachweis in M06, M07 vollständiges Dashboard, M08 Langzeit-/Ressourcen-/Fehlalarmkalibrierung. Parameter sind vorläufige Engineering-Defaults für Beobachtung, keine freigegebenen Produkt-/Recovery-Grenzwerte.

## M07 – lokales Dashboard (FMHC-10)

Die Präsentationsprojektion wird aus denselben verifizierten M03-Batches wie M06 aufgebaut und nach erfolgreichem Append bzw. beim Startup ersetzt. Keine zusätzlichen Geräteabfragen, Dateien oder Store-Reads pro Statuspoll. GET /api/dashboard nutzt bestehende Host-/Loopback-/Token-Grenzen, liefert nur einen unveränderlichen begrenzten Cache (bis zu 20 Frames, 1024 Serien, 512 Ereignisse, vorhandenes 8-MiB-Exportfenster); bei Speicherfehler keine alte Projektion. Browser lädt bei neuer Run-ID, prüft Epoch und Run-ID, trennt fehlende/veraltete Health-Bewertung von historischer Topologie. M06 bleibt autoritative Bewertung; dessen Vergleichsgrenzen werden für benachbarte Frames wiederverwendet, keine zweite Health-Schwelle. Serienwerte nur bei eindeutigem ID-/Semantiktupel und verified_read mit reported/consistent_shared_evidence, finite und in zulässigem Bereich. Fehlend ist nicht null. Verlauf in Speicherreihenfolge, exakte UTC-Zeitstempel und ursprüngliche numerische Werte in Detailtabelle, keine Linien über Lücken oder Vergleichsgrenzen. Fehlender historischer Medium-Kontext wird nicht als WLAN ergänzt. Band/Kanal nur anhand normierter Schnittstellen-/Radio-Assoziation, Kanal nur eindeutig verifiziert. Modell/ID-Suffix statt ungeprüfter V2-Namenszuordnung. Inventar und Diagnose bleiben getrennt; keine Änderungen an Persistenzformaten, Scheduling, Authentifizierung oder Recovery-Grenzen. Ressourcentest und empirische Kalibrierung in M08.

### Lokale Geräteidentität und Alias-Projektion (FMHC-14)

Der bestehende HMAC-Pseudonymraum für Messgeräte bleibt unverändert. Die private Alias-Evidenz wird ausschließlich aus dem akzeptierten Mesh-Master-Snapshot abgeleitet: valide unicast MAC-48, keine doppelte MAC in der gelieferten Topologie, passender bekannter Gerätetyp, exakte Übereinstimmung mit der bereits berechneten Mess-ID. UID-Fallbacks sind keine durable Alias-Evidenz. Namen aus `device_friendly_name` bzw. `device_name` sind begrenzte lokale Anzeige-Metadaten und werden nicht in die normalisierte oder bereinigte Telemetrie übernommen. Sie beweisen weder physische Hardware-Identität noch Authentifizierung des Repeaters.

Der separate geschützte Registry-Datensatz `(Master-ID, Geräte-ID, Modell, Alias)` ist versioniert und besitzt eine unabhängige Edit-Revision. Die schreibende lokale API erfordert ausdrückliche Bestätigung, aktuelle Snapshot- und Registry-Revision, passende verwaltete Profilrevision, lokale Token-/Origin-Prüfung sowie einen eindeutigen aktuellen Master und Gerätebeleg. Das Profil und die History bleiben unverändert. Eine historische Namensanzeige ist keine aktuelle Identitätsbestätigung. Bei Ersatzhardware mit neuer ID findet keine Migration statt; bei gemischten Master-Kontexten wird in der Serienprojektion kein Alias geraten. Alias-Speicherfehler haben keine Recovery-Wirkung und verändern nicht die Health-Engine. Kein Klartext-Fallback auf Plattformen ohne Schutzprovider.

FMHC-14 Nachqualifikation F1–F5: getrennte geschützte `device-identity-evidence-v1`-Registry mit Master-/Profilrevision, letzter eindeutig qualifizierter Namens- und Geräteidentität samt Zeitpunkt; keine Übertragung auf unbekannte Ersatzgeräte. Aktuell mehrdeutige bzw. widersprüchliche Identität sperrt auch nach Neustart die Bearbeitung. Offline-Metadatenänderung nur bei unveränderter Profilrevision und qualifizierter gespeicherter Identität; lokaler Alias-Speicher bleibt formatgleich. Inventarbindung stammt ausschließlich aus der bestehenden direkten, authentifizierten und eindeutigen Discovery-Korrelation oder dem direkt korrelierten authentifizierten Master-Abruf. Ein ungebundenes Ziel behält eine vorläufige Bezeichnung. Editor ausschließlich im Mesh-Management, lokale Fehlerrückmeldung und autoritativer gespeicherter Zustand. Keine Änderung an Mess-IDs, Baselines, History-Schema, Zugangsdaten, Zertifikaten oder Netzwerkaufrufen durch Aliasbearbeitung.


### FMHC-15: begrenzter Extended Telemetry Collector (P0)

Der Collector erzeugt eine getrennte last-cycle RAM-Projektion aus akzeptierter M02-Topologie und demselben Mesh-Abruf. Schlüssel: Master, MAC-basierte Geräteidentitäten, Link-/Interface-Scope, Band, Abfrageseite/Richtung, Metrik und Einheit. Zusätzliche Peer-Breiten sind optional, erfordern die vorhandenen BSSID-/MAC-/Kanal-/Service-/Auth-Gates und gespeicherte HTTPS-Ziele; keine automatische Trust-Neuregistrierung bei Zusatzgeräten. Zusatzbudget höchstens 8 s (mit Reserve innerhalb der bestehenden 30-s-Masterfrist), 48 logische Operationen und 16 Peer-Requests. Keine Polling-Taktänderung. Terminale optionale Fehler blockieren weitere Peer-Zusatzreads derselben Sitzung, nicht den erfolgreichen Basissnapshot. Kein neues v1-History-Schema, keine Baseline-/Health-/Recovery-Änderung. Fehlende oder mehrdeutige Daten bleiben ohne Wert. Export ist laufgebunden, ohne private Namen und Rohidentitäten; tatsächliche native Abdeckung und Kosten bleiben zu prüfen.

### FMHC-16 History 2.0 – kompatibles Inkrement 1

V1 bleibt Owner von Legacy-Historie, Health- und 20-Record-Projektion. V2 ist ein unabhängiger Store mit gleicher Lock-/Checksum-/Atomic-Commit-/Retention-Semantik und separater Verzeichnis-/Schema-Grenze. V2-Rohrecords übernehmen nur bestätigte V1-Batches, den run-/master-/source-/scope-/zeitgebundenen P0-Collector und optional bestehende zentrale ICMP-Endpunktevidenz. Separate Budget- und Fehlergrenzen; zusätzlicher Speicherbedarf für Kontextkopien. Kein v1-Backfill und kein Dual-Store-Atomaritätsversprechen: ein Ausfall zwischen Writes kann einen V2-Record fehlen lassen, V1 bleibt erhalten. Alte Binärdateien lesen weiterhin V1. Expliziter lokaler Range-POST unter bestehender Origin-/Token-Grenze ausschließlich im Leerlauf, 5 s Lesebudget, begrenzte Ergebnisgrößen, numerische Aggregation oder diskrete Breitenzählung getrennt, Master/Serienmetadaten getrennt, konservative Kontext-/Run-Grenzen, fehlende Daten nicht interpoliert. Abfrageaggregationen sind noch keine dauerhaft verdichtete Langzeitebene. Keine Health-/Baseline-/Recovery-Semantik geändert. Weitere Retention-/P1-/Ressourcenarbeit bleibt separat offen.

### FMHC-16 Inkrement 2: retention-safe Langzeitarchiv

Separater append-only `history-rollup-v1` Store unter exklusivem Lock. Vor V2-Pruning wird ein begrenzter Stundenabschnitt (max. 64 Rohrecords) validiert, nach Kontext, Serienmetadaten, Run-Kontinuität und Zeit getrennt aggregiert, mit Run-/Record-Digests und Checksummen atomar geschrieben, synchronisiert und unabhängig zurückgelesen. Erst danach darf ein zugehöriger V2-Record gelöscht werden. Abbruch zwischen Commit und Prune ist idempotent; Rohdaten/Archiv können überlappen, deshalb getrennte Abfrage, kein doppeltes Zählen. Fehler/Archivbudget blockieren Pruning; kein automatischer Archivverlust. Separate lokale V2-Startpolicy innerhalb alter Obergrenzen; keine Änderung von V1/Health. Expliziter manueller idle-only Archivaufbau (keine Löschung), separate Range-Abfrage bis 365 Tage, archivierte Min/Max/Counts und kategoriale Breiten, keine Median-Rekonstruktion, kein Zusammenführen von Teilsegmenten, keine interpolierten Randwerte. Fester Speicher-/Datei-/Run-Cap, Ergebnislimits; MIPS- und Dauerbetriebsressourcen noch zu qualifizieren. Keine P1-/Baseline-/Recovery-Semantik.

### FMHC-16 Inkrement 3A: Offline-Sicherung

Explizite lokale History-Maintenance-CLI ohne Geräte-IO. Backup sperrt die vorhandenen V1/V2/Archiv-Verzeichnisse exklusiv, validiert vorhandene unveränderte Records direkt statt Store.Open (keine Retention), prüft Archiv-Duplikate und Überlappungsdigests, kopiert nur die drei Historienverzeichnisse und optionale Policy in ein neues Ziel. Manifest mit Dateihashes, Version, Größen und Prüfsumme zuletzt; Restore validiert das tatsächliche Backup-Inventar gegen das Manifest und kopiert nur unabhängig inventarisierte, erlaubte Pfade. Kein Überschreiben oder Umschalten des Live-Profils, kein Schlüssel-/Credential-/Alias-Backup, keine neuen Geräteoperationen. Getrennte Fehlergrenzen, keine automatische Löschung partieller Zielordner; Restore-Erfolg durch separaten Abschlussmarker. Full-profile restore, GUI, Archiv-Lifecycle und P1 offen.

FMHC-16 Inkrement 3B: token-/origin-geschützter lokaler Policy-Endpunkt nur im Leerlauf, gebunden an den exklusiv geöffneten V2-Store, Revisionsprüfung der vorhandenen Policy, validierte Grenzen innerhalb bestehender Defaults, Temp-/Sync-/Rename-/Readback-Schreibvorgang. Keine live Änderung oder sofortige Retention. Getrennte aktive und nächste Startlimits, explizite Benutzerbestätigung, Archivkapazität im Status. Keine automatische Archivrotation oder weitere Geräteabfrage.

## FMHC-53 – freigegebene gemeinsame Serverkonfiguration

Owner bestätigt 20.12.2026: konsolidierter MVS aus [#53](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/53) ersetzt CP2–CP4a-HTTPS/CA/Basic-Auth. Unveränderte INI: einzig `[Server]`, `LocalhostOnly` und `Port`, Default true/8080. Beide Modi HTTP mit eigener Sitzung. Offline CLI init/reset unter OS-Prozesssperre, separate `http-auth-v1`-Datei mit PBKDF2-SHA256, keine Migration alter Auth-Daten. Keine Web-Ersteinrichtung, kein Zugriff vor Setup. Unabhängige 256-Bit-Sitzungen mit individuellem CSRF-Token, RAM-only ohne serverseitiges Ablaufdatum; persistentes HttpOnly/SameSite Strict Cookie (Browser-Laufzeitgrenzen). Logout aktuelle Sitzung, Passwortwechsel/Neustart alle Sitzungen. Privates direkt verbundenes IPv4-Subnetz am tatsächlichen Socket, localhost nur Loopback, keine DNS-/Forwarded-Ausnahmen. Optional fehlende Origin-/Fetch-Site-Header sperren nicht alleine. Referrer-Policy same-origin vermeidet von no-referrer verursachte Null-Origin-POSTs. Null-Origin bei POST nur mit nicht CORS-safelisted Login-Header und JSON bzw. mit weiterhin serverseitig geprüftem Sitzungs-CSRF-Token; keine CORS-Freigabe. Fremde Origins, fremde Fetch-Site-Werte und ungültige CSRF bleiben gesperrt. Diagnose enthält feste Header-Kategorien. Passwortpolicy: nicht leer und gültiges UTF-8; keine eigene Längen- oder Zeichenklassenbegrenzung, allgemeine Transport-/OS-Grenzen bleiben. Kein WAN, keine automatische Firewall-Mutation, HTTP absichtlich unverschlüsselt. Router-Credential-Schutz und bestehende Repair-Gates unverändert. Rate-Limit je IP ab 1 s exponentiell bis 300 s, eine gleichzeitige KDF-Operation. Begrenzter RAM-Ring (256 strukturierte Ablehnungen) ohne Secrets; geschützter Diagnoseexport. Ressourcenlimits (128 Sitzungen, 1024 IP-Einträge) sind technische Startwerte, keine Hardwarequalifikation. Native Smartphone-/OpenWrt-Abnahme offen.

### FMHC-11 CP2 – OpenWrt CredentialProtector

Owner-Freigabe [#7910350768](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/11#issuecomment-7910350768): expliziter Serverstart mit `--openwrt-credentials --data-dir <absolut>`, root, privates Datenverzeichnis auf anderem Dateisystem als /etc. `/etc/fmhc/credential.key` 32 Zufallsbytes, 0600, Ordner 0700, atomare Publish-ohne-Overwrite per Link und fsync. Standardbibliothek AES-256-GCM mit zufälligen Nonces; Envelope v1 plus Dateiname als AAD; bestehende Profil-/Store-Schemas und V1/V2-Provideridentität erhalten. Start prüft vorhandene Chiffrate, falscher/fehlender Schlüssel, Manipulation, falsche Rechte und Symlinks blockieren. Ohne explizites Flag kein Linux-Provider; Windows DPAPI unverändert. Kein Schutz gegen Root-Kompromittierung; interne Schlüsselablage muss auf tatsächlich internem persistierendem Flash liegen. CP2 erforderte manuelle USB-Mount/UUID-Prüfung. CP3 optionaler Dienst prüft UUID, ext4 und RW vor exec; der Linux-Prozess verifiziert Blockgerät, Mount und Datenverzeichnis und hält ein offenes Verzeichnis-Handle. Er prüft alle 5 s auf Austausch/Readonly und stoppt dann; normale Unmounts können durch offene Handles blockiert werden; kein Flash-Fallback bei Lazy-Unmount. Physische I/O-Fehler können weiterhin zu Datenverlust führen. Bestehende HTTP-LAN-Policy bleibt vorläufig unverändert, FRITZ-HTTPS-Trust unverändert. CP1 20.000 neue Verifier, 600.000 Legacy weiterhin lesbar, CP1 führte vorübergehend 15 Zeichen Mindestlänge ein; CP3 stellt die vorherige Policy aus #53 wieder her: nur nicht leer und gültiges UTF-8. Native CP3 Hardwareabnahme offen.

CP4 (#11): Die CP3-Shell-Dateisystemvergleiche waren auf dem nativen OpenWrt-System ohne stat nicht verlässlich. CP4 nutzt ausschließlich native Dateideskriptoren und Linux-Dateisystemidentität für Release/Binary/INI/Datenverzeichnis; kein Config-Create vor Mount-Prüfung. Shell prüft genau einen beschreibbaren ext4-Mount und erfolgreiche UUID-Abfrage; fehlende Befehle oder negative Resultate blockieren. Read-only Preflight prüft auch den INI-Vertrag ohne Start. SIGTERM wird vor Initialisierung registriert und propagiert an History-/Archivvalidierung, Dashboard-Export sowie HTTP- und Monitoring-Worker. Beim Stop werden keine neuen Prozess-abgebrochenen History-Paare begonnen; ein begonnener Schreibpfad bleibt bis zum Worker-Ende unter Daten-/Store-Locks. Der 30s procd-Timeout bleibt unverändert. Hardware-I/O und ein einzelner laufender Datensatz-/Archivwrite können weiterhin nicht hart unterbrechbar sein; CP3-Stop-Ursache nicht eindeutig nachgewiesen, native CP4-Abnahme erforderlich.


### History V3: kanonischer V2-Bestand (FMHC-80, v0.9.9)

Owner-Freigabe vom 27.12.2026 nach fehlgeschlagenem V1-Abgleich: V3 öffnet ausschließlich `history-v2` mit bestehendem V2-Record-Schema und dem vorhandenen `history-rollup-v1` sowie V2-Kaltpartitionen. V1-only-Messläufe werden bewusst nicht übernommen. `history-v1` und `history-v1-retired-*` werden vom aktiven History-Lifecycle weder geöffnet noch umbenannt oder gelöscht; das gemeinsame Speicherbudget inventarisiert weiterhin die belegten Dateigrößen. Bereits gültig nach V2 importierte Records bleiben kanonisch. Keine Migration oder neue Kodierung, kein V1-Abgleichsgate; kanonische Rohdaten-/Archivintegrität, Retention, Cache-Vertrag, geschützte Reconnect-/Watch-Historie und API-Aliase bleiben erhalten. Historische Abfragen richten sich nach dem validierten aktiven Store und Archivstatus. Authentifizierter Cache ersetzt weiterhin nicht die Hashprüfung. Native Messung und vollständige V3-Backup-/Restore-Qualifikation offen.
