# Phase 0 – Capability Discovery

Stand 2026-12-11. Untersuchungsplan, noch nicht ausgeführt. Ziel: reale Gerätefähigkeiten und Messgrenzen erfassen, bevor die Monitoring-/Health-Architektur verbindlich festgelegt wird.

## Umfang und harte Grenzen

Read-only gegenüber Gerätekonfiguration. Kein Reboot, kein Set-/Schreibaufruf, keine Aktivierung von Supportdiensten, kein Firmware- oder WLAN-Eingriff. Keine Portweiterleitung oder externe Erreichbarkeit erzeugen. Nur bekannte eigene Geräte/Netze, begrenzte Abfragerate und Timeouts. Last-/Durchsatztests mit relevantem Traffic erst nach ausdrücklicher Freigabe. Authentifizierung nur lokal konfigurieren, keine Secrets loggen. Unbekannte Action-Semantik nicht durch Ausführung ausprobieren.

## Zielgeräte und anfängliche Matrix

| Gerät | TR-064 | Telemetrie | Durchsatzendpunkt | Reboot-Action |
|---|---|---|---|---|
| 5690 Pro Wohnzimmer | Offen | Offen | Offen | Offen |
| 6000 Ankleidezimmer | Offen | Offen | Offen | Offen |
| 6000 Büro | Offen | Offen | Offen | Offen |
| 1200 AX Garage | Offen | Offen | Offen | Offen |
| 7590 Keller | Offen | Offen | Offen | Offen |

Alle Parent-Beziehungen siehe ARCHITECTURE.md. Uplink-Medium und FRITZ!OS-Versionen ermitteln, nicht voraussetzen.

## Untersuchungsschritte

1. **Inventar und Transport:** Geräteadresse lokal zuordnen, Modell, Firmware, Uptime und Erreichbarkeit prüfen. Discovery-/Servicebeschreibungen abrufen, verfügbare Dienste und Actions inventarisieren. Authentifizierung, TLS und Fehlerverhalten dokumentieren.
2. **Topologie:** auf dem Master nach dem Hosts-Service und X_AVM-DE_GetMeshListPath suchen; sofern nachgewiesen, den Mesh-Export read-only abrufen, Schema analysieren und mit bestätigter Topologie vergleichen. Dynamische IDs, Parent-Beziehungen, Schnittstellen und Uplink-Medium erfassen.
3. **Telemetrie:** verfügbare read-only Actions und Mesh-Felder prüfen: TX/RX-Linkrate, RSSI, Band, Kanal, Kanalbreite, Clients, Auslastung, Retries/Fehlerzähler, Betriebszeit und Ereignisse. Einheit, Richtung, Aktualisierungsfrequenz, Semantik und fehlende Werte dokumentieren. Werte möglichst mit Geräteoberfläche abgleichen.
4. **Aktive Probes:** begrenzte ICMP-Messungen (RTT, Verlust, Laufzeitschwankung), optional TCP-Verbindungs- und TR-064-Antwortzeit; lokale Referenz und Messhost-Last berücksichtigen. ICMP-Rate-Limit und Management-CPU als mögliche Störfaktoren dokumentieren.
5. **Durchsatzfähigkeit:** nach advertisiertem X_AVM-DE_Speedtest und dokumentierten geräteeigenen iPerf-/anderen Endpunkten suchen. Protokollversion (iPerf2 vs. iPerf3), Richtung, Aktivierungszustand und Authentifizierung klären. Keine Set-Actions ausführen; deaktivierte Dienste als solche erfassen. Ein unterstützter Dienst ist kein Nachweis tatsächlich messbarer Nutzdatenrate. Aktiver Lasttest separat freigeben. Falls keine geeigneten Endpunkte existieren: Messgrenze und alternative Indikatoren dokumentieren.
6. **Recovery-Fähigkeit:** DeviceConfig:1 / Reboot oder andere dokumentierte Neustart-Action in Beschreibungen identifizieren; nur Existenz und soweit lesend belegbar Berechtigungen erfassen. Keine Ausführung. Advertisiert bedeutet nicht praktisch verifiziert; Reboot-Test in Phase 4.
7. **Qualität und Ressourcen:** Wiederholbarkeit, Abfragelast, Timeouts, unterschiedliche Firmwarestände, Auth-Fehler, unsupported und teilweise verfügbare Daten prüfen. Monitoring-Host-Ressourcen später gesondert bewerten.

## Evidenzmodell

Je Gerät/Capability: Modell, Firmware, pseudonymisierte Gerätekennung, Dienst/Action/Quelle, Status, geprüfter Zeitpunkt, Abfrageart, Ergebnis/Fehlerklasse, Feldname, Einheit/Richtung, Datenalter und Grenzen. Status getrennt führen: unknown, advertised, verified_read, unsupported, inaccessible, error, not_tested. Für Recovery zusätzlich execution_verified erst nach späterer autorisierter Praxisprüfung.

## Erwartete Ergebnisse

- Lokaler Rohdatenexport (nicht in Git) und bereinigter Ergebnisbericht.
- Gerätespezifische Capability-Matrix mit nachgewiesenen und nicht verfügbaren Metriken.
- Topologie-Snapshot und Vergleich mit Nutzerangaben.
- Vorschläge für Monitoring-Intervalle, Messlast und Architektur auf Basis erhobener Daten.
- Liste offener Fragen und gesondert freizugebender Tests.

## Abnahme vor Phase 1

Jedes Zielgerät untersucht oder Blocker dokumentiert; unbekannte Fähigkeiten nicht als unterstützt darstellen. Keine Konfigurationsänderung und kein Reboot ausgelöst. Datenquellen/Einheiten und Grenzen nachvollziehbar; Exporte ohne Zugangsdaten. Durchsatzmessbarkeit und mögliche Proxy-Indikatoren klar getrennt. Nächste Architekturentscheidung auf Basis der Ergebnisse treffen.

## Referenzen zur späteren Prüfung

- [Offizielle FRITZ!-Schnittstellenübersicht](https://fritz.com/en/pages/interfaces)
- [iPerf3-Dokumentation](https://software.es.net/iperf/invoking.html)

Die genannten Service-/Action-Namen sind Untersuchungskandidaten aus der bisherigen Planung, keine bestätigten Capabilities der konkreten Geräte.

## Erweiterte Discovery (FMHC-13)

Separater manueller V2-HTTPS-Lauf, bestehende Run- und Trust-Gates, keine zusätzlichen Ziele oder aktive Lastmessung. Feldbezogene Projektion des erfolgreich gelesenen Master-Snapshots (Schema 8.7/9.5 bekannter Teilumfang); nur Mesh-Mitglieder, keine fremden Client-Werte. Pseudonymisierte Device-/Interface-/Link-Scopes, originale Richtung, Einheit, Abrufzeit und Abfragedauer; fehlende oder ungültige Werte bleiben unknown, widersprüchliche Spiegelbelege conflicting. Gerätealias im privaten lokalen Export, nicht im bereinigten Feldkatalog. Supported streams sind Fähigkeiten pro Breite, keine aktiven Streams. WAN-Bytezähler sind keine Peer-Bytezähler. Letzte Herstellerlatenz nur bei SUCCESS, Messpfad unbekannt. Die zusätzliche Peer-Breitenabfrage GetSpecificAssociatedDeviceInfo (WLANConfiguration §2.21) benötigt eindeutig korrelierte lokale BSSID und Peer-Interface-MAC desselben Snapshots sowie exakt advertisiertes einziges Eingabeargument. 0 bedeutet unbekannt. Maximal 64 Aufrufe, bestehende Auth-Abbruchgrenze; kein generischer SOAP-Input. GetWLANConnectionInfo beschreibt den anfragenden Client, wird nicht als Uplink benutzt. Andere Quellen bleiben Kandidaten. Keine Historien-/Health-Schemaänderung; keine automatische Alias-Zuordnung. GUI-Korrelation und Aktualisierungsfrequenz bleiben offene native Qualifikation.

Quellen: https://fritz.support/resources/Mesh-Topology_Schema_v8.7.json und https://fritz.support/resources/TR-064_WLAN_Configuration.pdf.

### FMHC-13 Iteration 3 – zusätzliche Evidenz (14.12.2026)

Die Praxis aus Iteration 2 belegt alle sieben bandspezifischen Peer-Breiten jeweils von einer Seite, einschließlich GUI-Gegenprobe 80 MHz; Reverse-Identitätsgrenzen bleiben erhalten. Hersteller-RTT aktualisiert, Messpfad und Takt nicht geklärt. Siehe Issue #13 und Ledger.

- Hersteller-Schema 8.7 ist lesbar; 9.5 war nicht abrufbar. Supported-stream-Tabellen werden als Fähigkeiten je Breite, niemals aktive Streams behandelt. Ergänzende Formdiagnose unterscheidet fehlend, null, leer, unzulässige Tabelle, doppelte Breite, Nullanzahl und gültige Tabelle; einzelne positive Breitenwerte nur nach vollständig eindeutiger Struktur. Nullanzahl bleibt unbekannt.
- Zusätzliche dokumentierte Interface-Kontexte: Steering/11k/11v/RRM/Legacy, Blocking-State, Hersteller-RCPI-Positionsrating, Puncturing-Bitmap und regulatorische Leistung (nicht tatsächliche Sendeleistung). Hersteller-Link-Availability 0–100 %, 255 unbekannt; Richtungsbeschreibung im Schema uneindeutig, daher nur Feldlabel, keine Richtung oder Paketverlustbehauptung.
- Bereits ausgeführte GetSpecificAssociatedDeviceInfo liefert zusätzlich Speed (ui2) und SignalStrength (ui1); positive, typbegrenzte numerische Rohwerte nur bei authentifizierter Association. Keine Annahme von Einheit/Richtung/Signalprozentsatz oder dBm. Kein zusätzlicher Aufruf, keine Lockerung von Trust/Identität. GetInfo des WLAN-Service liefert AP-Standard, Band, Status und Beacon-Typ nur im Service-Scope; nicht ausgehandelter Peer-Modus. Neue Service-/Peer-Felder mit tatsächlicher Abfragedauer.
- Fixed-key Präsenz-/Typdiagnose für mögliche aktive Streams, QoS/Signalflags und Peer-Fehler-/Traffic-Counter auf Node-/Metrics-/Interface-/Link-Ebene; keine beliebigen Feldnamen oder Rohwerte, keine Werteinterpretation ohne Quellenvertrag. Vorhandensein ist not_tested, Abwesenheit ist kein Unsupported-Beweis. Das dokumentierte Schema 8.7 und die dokumentierte Peer-Action enthalten keine aktiven Streams, Retransmissions, Peer-Traffic oder WMM/STBC/LDPC/PMF/MU-MIMO. WLAN-GetStatistics liefert seit FRITZ!OS 8.10 nur Null; LAN-Statistik ist kein Peer-Verkehr. GUI-only-Felder erfordern weitere belegte Schnittstellen-Discovery, kein Web-UI-Scraping implementiert.

Quellen: [Mesh-JSON v8.7](https://fritz.support/resources/Mesh-Topology_Schema_v8.7.json), [WLANConfiguration §§2.2, 2.21, 2.27, 3](https://fritz.support/resources/TR-064_WLAN_Configuration.pdf), [LANEthernetInterfaceConfig](https://fritz.support/resources/TR-064_LAN_Ethernet_Interface_Config.pdf). Keine neue Geräteoperation, keine Persistenz-/Health-Schemaänderung; native Wiederholung erforderlich.
