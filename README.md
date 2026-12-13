# FRITZ!Mesh Health Center

Autonomous FRITZ!Mesh monitoring, proactive detection of network performance degradation, topology-aware diagnostics, and controlled self-healing through targeted device recovery. Designed for continuous local operation without dedicated measurement clients at access points.

## Projektziel

Schleichende Verschlechterungen im Heimnetz erkennen und nach Möglichkeit beheben, bevor sie beim Streaming oder bei Videoanrufen auffallen. Ein erreichbarer Access Point ist nicht zwangsläufig leistungsfähig.

Das System soll kontinuierlich lokal arbeiten, die vorhandenen FRITZ!-Geräte selbst überwachen und gezielte Neustarts ausschließlich nach einer definierten Recovery-Policy auslösen (Wartungsfenster oder Benutzerfreigabe). Zusätzliche dauerhaft verfügbare Mess-Clients hinter den Access Points sind keine Voraussetzung.

## Status

**Phase 0 – Capability Discovery (Planung, [FMHC-1](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/1)).** Go, lokales Webinterface und eigenständige Neuentwicklung sind für FMHC-1 freigegeben. Bestätigter technischer Rahmen: Go 1.27.5, Windows x64, portable EXE ohne separate Sprachruntime, SemVer (Ziel v0.1.0), modulare Struktur, GitHub Actions und reproduzierbare ZIP-Artefakte mit SHA-256. Implementierung autorisiert; v0.1.0 im Work-Path, noch nicht als Release qualifiziert. Unterstützte Schnittstellen, Messwerte, Durchsatzendpunkte und Neustartfähigkeit müssen an den realen Geräten nachgewiesen werden. Keine automatische Recovery aktiviert.

## Capability Explorer v0.1.0 – Entwicklungsstand

Die Anwendung ist für Windows x64 vorgesehen und enthält die lokale Browser-Oberfläche. Nach qualifiziertem Build ZIP entpacken und EXE starten. Ersten Endpunkt als Mesh Master bestätigen. Erkannte weitere Ziele einzeln oder gemeinsam zur Liste hinzufügen; gemeinsame Zugangsdaten nur auf ausdrückliche Aktion in leere HTTPS-Felder übernehmen. HTTPS mit regulärer Zertifikatsprüfung oder unabhängig bestätigtem SHA-256-Pin; HTTP nur ohne Zugangsdaten. Kein TLS-Downgrade. Der lokale Benutzerkonfigurationsordner enthält einen stabilen Pseudonymisierungsschlüssel und optional ein Windows-DPAPI-geschütztes Setup-Profil (Version 1, aktueller Benutzer; kein Klartext-Fallback). Speicherung einschließlich optionaler Zugangsdaten, Laden und Löschen sind explizite Aktionen. Keine automatische Verbindung bei Laden. Das Profil ist eine Konfiguration, keine aktuelle Geräteverifikation; Speicherung ist auch vor erfolgreicher Discovery möglich und empfohlen, wenn Zugangsdaten freiwillig mitgespeichert werden sollen (Eingabefelder werden nach Start geleert). DPAPI schützt nicht vor Schadsoftware unter demselben Benutzerkonto.

Der bereinigte JSON-/Markdown-Bericht ist getrennt von lokaler Roh-Evidenz (ausgewählte Originalfelder des Mesh-JSON und lokale Service-Inventare, keine vollständigen SOAP-Antworten). Lokale Roh-Evidenz kann IP-/MAC-Adressen enthalten und darf nicht in Git gelangen. Fehlende Messwerte und nur angebotene Actions bleiben sichtbar. Die Berichtsfelder `target_scope` und `probe_parameters` dokumentieren bestätigte und versuchte Ziele, direkt geprüfte Mesh-Mitglieder und die konfigurierte ICMP-Grenze ohne IP-Adressen. `evidence_ref` verweist auf die lokale Service-Instanz oder den Mesh-Snapshot; es ist kein Nachweis einer vollständigen Rohantwort. Ein nur im Snapshot erkanntes Gerät bleibt ohne direkte Prüfung `not_tested` und der Lauf `partial`. CP-12: Zertifikat lokal als einzelne DER-/PEM-Datei importieren, Fingerabdruck nach unabhängiger Prüfung je Endpunkt bestätigen; keine automatische Vertrauensübernahme oder Änderung des System-Zertifikatsspeichers. Pin bleibt im Browser-Tab oder wird auf ausdrücklichen Wunsch im geschützten Profil gespeichert; bei Endpunktänderung werden Pin und Zugangsdaten gelöscht. CP-13 ergänzt eine begrenzte, bewusst abgebrochene TLS-Zertifikatsbeobachtung ohne HTTP oder Zugangsdaten. Sie zeigt nur einen unbestätigten Fingerabdruck; keine automatische Vertrauensübernahme. Ein unabhängig bestätigtes Zertifikat oder ein unabhängig verifizierter manueller Pin bleibt erforderlich. Berichte enthalten nur feste Fehlerklassen und den erfolgreichen Transportmodus, keine Pins. Mesh-Schema 9.5 wird als beobachtete Teilkompatibilität ausgewiesen (öffentliche Herstellerreferenz 8.7); unbekannte Schema-Versionen bleiben unbestätigt. Radio-IDs und Betriebsmodi gruppieren logische WLAN-Schnittstellen, nicht bewiesene physische Funkmodule. Ungültiger Kanalkontext unterdrückt numerische Werte. Link-UID, Gegenstelle, Richtung und gemeldete Interface-Zuordnung bleiben getrennt; widersprüchliche Duplikatwerte werden nicht ausgewählt. Modellnormalisierung berücksichtigt explizite Varianten, die konkrete 7590-Bezeichnung bleibt bis zur Praxisprüfung offen. Die WLAN-Paketzähler sind laut [Herstellerdokumentation, §2.27/2.28](https://fritz.support/resources/TR-064_WLAN_Configuration.pdf) seit FRITZ!OS 8.10 nicht als reale Messwerte verwendbar. Die Felder werden deshalb ab dieser Version als `unsupported` ohne numerischen Wert ausgegeben; bei nicht eindeutig interpretierbarer Firmware als `unknown`. Die Aktion selbst kann erfolgreich lesend verifiziert sein. LAN-Statistiken verwenden die gesondert dokumentierten [LAN-Feldnamen](https://fritz.support/resources/TR-064_LAN_Ethernet_Interface_Config.pdf); sie sind kumulative Zähler, keine aktuelle Nutzdatenrate. Nicht dokumentierte Fehler- oder Retransmissionsfelder werden nicht als gültige Werte angenommen. Die [Speedtest-Aktivierungsflags](https://fritz.support/resources/TR-064_Speedtest.pdf) für LAN und WAN werden ausschließlich lesend inventarisiert; keine Dienste werden aktiviert oder extern exponiert. Kein Reboot, keine Dienstaktivierung, kein Lasttest. `--version`, `--no-browser` und `--self-test` sind verfügbare CLI-Modi. Native ICMP-Messung nur für Windows; andere Plattformen melden nicht verfügbar. CP-13 misst auch bei fehlgeschlagenem TR-064-Describe auf bereits eindeutig aufgelösten privaten, bestätigten Zielen. Keine Messung bei fehlender Zielvalidierung, Duplikat oder Abbruch. Zielversuche enthalten Index, pseudonymisierte Versuchs-ID und ggf. eindeutige Snapshot-Kandidaten-ID mit expliziter Evidenzstufe; Adresskorrelation ist kein Identitätsnachweis. Messstandort optional als Nutzerangabe (Zielindex und LAN/WLAN), nicht als verifizierter Weiterleitungspfad. Tatsächliche Geräteabnahme steht aus.

## Geplanter Funktionsumfang

- Dynamische Mesh-Topologie und Geräteinventar
- Aktives Monitoring (Erreichbarkeit, RTT, Paketverlust, Laufzeitschwankungen)
- Passive Telemetrie, soweit verfügbar
- Individuelle Baselines, Trendanalyse und topologiebewusste Fehlerlokalisierung
- Optionale lokale Nutzdatenmessung über nachgewiesene geräteeigene Messendpunkte
- Kontrollierte Recovery, Vorher-/Nachher-Messungen und Langzeithistorie
- Lokale Bedienoberfläche und Benachrichtigungen (geplant)

## Einstieg in einen neuen Entwicklungs-Chat

**[INITIAL_PROMPT.md](docs/INITIAL_PROMPT.md)** ist der einzige Einstiegspunkt. Er rekonstruiert den aktuellen GitHub-Stand einschließlich aktiver Issues, Rolling Comments, Work-Branches, Checkpoints und verfügbarer CI-Evidenz. Keine früheren Chats oder Source-ZIPs erforderlich.

## Dokumentation

| Datei | Zweck |
|---|---|
| [Initial Prompt](docs/INITIAL_PROMPT.md) | Verbindlicher Bootstrap und Chat-Fortsetzung |
| [Development Guidelines](docs/DEVELOPMENT_GUIDELINES.md) | Engineering und Validierung |
| [GitHub How-To](docs/GITHUB_HOWTO.md) | Issues, Rolling Comment, Git-Operationen |
| [Release Process](docs/RELEASE_PROCESS.md) | Qualifikation und Veröffentlichung |
| [Rolling Comment Template](docs/templates/WORK_PATH_ROLLING_COMMENT.md) | Aktives Issue-Ledger und Chat-Provenienz |
| [Build Reporting](docs/BUILD_DEPLOYMENT_REPORTING.md) | Build-/Release-Berichte |
| [AGENTS.md](AGENTS.md) | Entwicklungs- und Sicherheitsregeln |
| [ROADMAP.md](ROADMAP.md) | Phasen und Abnahmekriterien |
| [HANDOVER.md](HANDOVER.md) | Kanonischer aktueller Projektstand |
| [CHANGELOG.md](CHANGELOG.md) | Änderungshistorie |
| [Anforderungen](docs/REQUIREMENTS.md) | Bestätigte Ziele und abgeleitete Anforderungen |
| [Architektur](docs/ARCHITECTURE.md) | Architekturentwurf, Topologie, offene Entscheidungen |
| [Capability Discovery](docs/CAPABILITY-DISCOVERY.md) | Read-only Untersuchungsplan |

## Betrieb und Datenschutz

Ein zentraler, dauerhaft erreichbarer Monitoring-Host ist vorgesehen; seine Hardware und der endgültige Technologie-Stack für den Dauerbetrieb sind noch nicht beschlossen. Keine Zugangsdaten, unbereinigten Supportdaten, privaten Gerätekennungen oder realen Messdaten in Git speichern. Das Repository bleibt privat. Ausschließlich private Eigennutzung ist ausdrücklich freigegeben; keine öffentliche Weiterverbreitung und keine Open-Source-Freigabe des FMHC-Quellcodes. Siehe [PRIVATE-USE.txt](PRIVATE-USE.txt) und [THIRD-PARTY-NOTICES.txt](THIRD-PARTY-NOTICES.txt). Die Original-Lizenz-/Patentdateien der festgelegten Go-Toolchain werden beim Packaging geprüft und im Binär-ZIP mit SHA-256-Manifest eingebunden.

Herstellerreferenz: [FRITZ! Interfaces](https://fritz.com/en/pages/interfaces).

### CP-14: gezielte Authentifizierungsdiagnose

Die erste bereits erlaubte `DeviceInfo/GetInfo`-Abfrage wird als Vorprüfung verwendet. Kein doppelter Vorprüfungsaufruf. HTTP 401/403/503, fehlende Zugangsdaten, nicht unterstützte oder ungültige Digest-Challenges und Ablehnung nach genau einem Digest-Anmeldeversuch werden getrennt protokolliert. HTTP 200 ohne Challenge belegt keine Prüfung der Zugangsdaten. SOAP-Fehlercodes sind getrennt von HTTP-Statuscodes. Nur fest definierte Metadaten (Verfahren, Algorithmus, qop, Status und Versuch) werden exportiert; keine rohen Header, Realm, Nonce oder Zugangsdaten. Nach terminaler Authentifizierungsablehnung werden geschützte Abfragen übersprungen, zwei bekannte öffentliche Lesekandidaten ohne weiteren Credential-Retry bleiben möglich. HTTP 503 stoppt sämtliche weiteren SOAP-Abfragen für das Gerät; Beschreibungen und ICMP bleiben unabhängig. Kein automatischer Wiederanlauf. Einzelgerätetest über „Authentifizierung testen“ nutzt exakt ein bestätigtes HTTPS-Ziel, keine Mesh-Discovery und kein ICMP; der vorherige Bericht wird ersetzt. Die Ursache der nativen CP-13-Ablehnung ist weiterhin offen.

### CP-15: direkter Start und eindeutige Laufzuordnung

Der Klick auf „Discovery starten“ bzw. „Authentifizierung testen“ autorisiert den ausgewählten Read-only-Lauf; kein globaler Eigentums-Bestätigungshaken und kein zusätzlicher Auth-Test-Dialog. Zertifikat, Beobachtung, Profil, gemeinsame Zugangsdaten und private Roh-Evidenz behalten ihre separaten Bestätigungen. Benutzername und Kennwort müssen gemeinsam eingegeben oder beide leer gelassen werden. Der Server bestätigt den Start mit einer neuen Lauf-ID; Status, Ergebnis, Abbruch und Export werden daran gebunden. Vor der Bestätigung bleibt der alte Bericht als solcher gekennzeichnet, bei abgelehntem Start bleiben Eingaben erhalten. Erst nach gültiger Annahme werden die betroffenen Zugangsfelder geleert; während eines neuen Laufs ist kein alter Bericht exportierbar. Fehlende Antwort ist keine Startbestätigung; kein automatischer erneuter Start. Berichte kennzeichnen die Autorisierung als `explicit_start_request`, keine unabhängig nachgewiesene Eigentümerschaft. Die lokalen Ziel-, TLS-, Allowlist- und Probe-Grenzen bleiben unverändert.

### CP-16: experimentelle aktive Durchsatzmessung

„Durchsatz messen“ startet nur nach separater Bestätigung für genau ein HTTPS-Ziel mit vollständigem Zugangsdatenpaar. Der neue Pfad benötigt frisch nachgewiesenen Digest-Lesezugriff, genau einen angebotenen Speedtest-Dienst, lokal aktiviertes TCP auf Port 4711, ausdrücklich deaktivierte WAN-Speedtest-Flags und lesbare Empfängerzähler. Keine Dienstaktivierung, kein ResetStatistics, kein Scan, keine automatische Messung oder Gegenrichtung. Ein nativer Go-TCP-Client sendet einen 24-Byte-Legacy-iPerf2-Kandidatenheader und begrenzte Testdaten (maximal 16 MiB einschließlich Header, maximal 5 s für den Datenpfad). Die Sender-Schreibrate ist keine verifizierte Nutzdatenrate am Empfänger. Die separat gelesene Zählerdifferenz ist aggregiert über Speedtest-Empfangsverkehr und nicht einem Stream zugeordnet. Unveränderte oder rückläufige Zähler bleiben unklar. Das Zeitlimit kann eine langsame Messung regulär begrenzen; die dabei beobachtete Schreibrate ist als zeitbegrenzt gekennzeichnet. Kein Nachweis maximaler Pfadkapazität. Realgeräte-/iPerf2-Kompatibilität ausstehend; keine zusätzliche EXE oder Abhängigkeit. Herstellervertrag: https://fritz.support/resources/TR-064_Speedtest.pdf; iPerf2-Headerfelder: https://www.wireshark.org/docs/dfref/i/iperf2.html . Aktive Tests können Streaming/Videoanrufe beeinflussen; ausschließlich bewusst starten. Die ursprüngliche Discovery bleibt lasttestfrei.

### CP-17: persistentes Mesh-Management

Beim Programmstart wird ausschließlich die lokale geschützte Einrichtung geladen, kein FRITZ!-Zugriff. Bestehendes `setup-v1.dpapi` kann einmalig ohne erneute Eingabe übernommen werden; es bleibt unverändert als Rollback. `setup-v2.dpapi` speichert Geräte-IDs, Bezeichnungen, Endpunkte, bestätigte Pins, Standard-Zugangsdaten, individuelle Overrides und Messstandort unter Windows DPAPI. Änderungen werden bei Übernahme direkt gespeichert; der Browser erhält keine gespeicherten Kennwörter. Revisionen verhindern veraltete Änderungen innerhalb einer Instanz. Nur eine FMHC-Instanz gleichzeitig verwenden. Ein Endpunktwechsel verwirft dessen Pin und Zugangsdatenzuordnung. Kein automatisches Pinning: Mehrfachimport ordnet ausschließlich eindeutige Fingerprint-Treffer zwischen unabhängig ausgewählten Zertifikaten und untrusted TLS-Beobachtungen zu, anschließend separate Bestätigung. Neue Geräte werden ohne Zugangsdaten übernommen und können gezielt dem Standard-Zugang zugeordnet werden. Authentifizierung/Discovery/Throughput starten weiterhin nur durch expliziten Klick; aktive Durchsatzmessung zusätzlich bestätigen. Keine Konfigurationsmutation an FRITZ!-Geräten. Das Dashboard zeigt Einrichtung, nicht laufende Health-Überwachung.

CP-17 ergänzt außerdem den direkten Einzelgerät-ICMP-Test ohne HTTPS/SOAP oder Credentials und ohne Discovery. Vollständige Discovery mit eindeutig direkt korrelierten und Digest-verifizierten Geräten aktualisiert eine historische Topologie-Beobachtung im geschützten V2-Inventar (Zeitstempel, Modell, Firmware, abgeleiteter Parent/Uplink). Teilberichte oder mehrdeutige Zuordnungen überschreiben sie nicht. Endpunkt-/Pinwechsel invalidiert die betroffene Beobachtung; abhängige Parent-Verweise werden bereinigt. Es handelt sich nicht um Live-Health-Status. Löschen des V2-Profils lässt V1 unverändert.
