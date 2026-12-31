# FRITZ!Mesh Health Center (FMHC)

Lokales Monitoring, topologiebewusste Diagnose und historische Analyse für FRITZ!Mesh-Netze – ohne dauerhaft verfügbare Mess-Clients an den Access Points.

**Entwicklungsstand: v0.9.17 CP1 · 31.12.2026 · Vorabversion, kein öffentlich freigegebenes Binär-Release.**

## Wozu dient FMHC?

Ein erreichbarer Access Point ist nicht zwangsläufig leistungsfähig. FMHC soll schleichende Verschlechterungen und wiederkehrende Verbindungsabweichungen sichtbar machen, bevor sie beim Streaming oder bei Videoanrufen auffallen. Dazu erfasst die Anwendung verfügbare Gerätetelemetrie, stellt das Mesh und seine Verbindungen dar und vergleicht qualifizierte Beobachtungen mit individuell gesetzten Sollwerten.

Das langfristige Ziel ist eine kontrollierte, evidenzbasierte Recovery. Automatische Router- oder Repeater-Neustarts sind **nicht** Bestandteil des aktuellen Produktstands.

## Funktionsumfang

| Bereich | Im aktuellen Entwicklungsstand vorhanden |
|---|---|
| Dashboard | Monitoringstatus, aktuelle Beobachtungen, Erfassungs- und Ressourcenstatistik |
| Mesh-Übersicht | Infrastruktur und überwachte Endgeräte, kompakte Topologiedarstellung, Gesamtstatus und Verbindungsdetails |
| Netzwerkgeräte | Geräteinventar, Aliasnamen, Aufnahme und Entfernung überwachter Endgeräte, beobachtete bzw. nicht belegte Verbindungen |
| Soll/Ist | Individuelle Vorgaben für qualifizierte Mesh-Linkwerte sowie AP-/Band-Zuordnung von Endgeräten; getrennte Evidenz und Status für fehlende Vorgaben |
| Monitoring | Wiederkehrende Master-Abrufe, begrenzte optionale Peer-Abfragen, Service-Caching und kontrollierte Parallelisierung |
| Historie | Lokale V2-Rohdaten, Kaltbestand und Archiv; historische Verbindungs-, Signal- und Abweichungsansichten |
| Reconnect | Ausdrücklich bestätigter Einzelclient-Reconnect mit Vorprüfung, Testlauf, Verifikation und geschütztem Aktionsverlauf im nachgewiesenen Funktionsumfang |
| Diagnose | Technische Erfassungsinformationen, Authentifizierung, Messungen und getrennte Exportformate |
| Einstellungen | Monitoring, Webserver, Administratorzugang, Gerätezugangsdaten, Zertifikatsvertrauen und Speicherverwaltung |

Die Tabelle beschreibt implementierte Funktionen, nicht eine vollständige native Abnahme aller Geräte, Firmwarevarianten oder Betriebszustände. Bekannte Einschränkungen und weitere Arbeiten stehen in den [Issues](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues).

## Plattformen und Architektur

| Ziel | Einordnung |
|---|---|
| OpenWrt MIPS softfloat | Ressourcenbegrenzter Dauerbetrieb auf der FRITZ!Box 7362 SL mit externem USB-Datenträger; native Praxiserfahrung vorhanden |
| Windows x64 | Portable Anwendung mit lokalem Webinterface; eigener CI-Paketpfad |

FMHC ist in Go (festgelegte Toolchain 1.27.5) implementiert. Die Browser-Oberfläche dient der Bedienung und Darstellung; die Erfassung, Persistenz und Sicherheitsentscheidungen liegen serverseitig. Resource-Constrained First und Thin Server / Rich Client sind Leitprinzipien: begrenzte Parallelität, Speicher- und I/O-Budgets, keine unnötigen Routerabfragen. Ein Browser muss für laufendes Monitoring nicht geöffnet bleiben.

Siehe [Architektur](docs/ARCHITECTURE.md) und [Anforderungen](docs/REQUIREMENTS.md).

## Einstieg und Betrieb

Es gibt derzeit keine öffentlich freigegebenen offiziellen Binär-Releases. Die GitHub-CI erzeugt Entwicklungsartefakte für beide Zielplattformen; deren erfolgreiche Erstellung ist keine Freigabe zur öffentlichen Verteilung oder zum Deployment.

### Windows

1. Autorisiertes, passendes ZIP vollständig entpacken und Prüfsummen gemäß Paket prüfen.
2. Bei einer **Neueinrichtung** und vollständig beendetem FMHC im Programmordner PowerShell öffnen und den Administratorzugang interaktiv einrichten:

   ```powershell
   .\FRITZ-Mesh-Health-Center.exe --init-lan
   ```

3. EXE starten und im Browser anmelden. Die Standardkonfiguration verwendet Loopback und Port 8080; bestehende INI und Daten bei Updates erhalten.
4. Mesh Master und Gerätezugänge bewusst konfigurieren, Zertifikatsvertrauen prüfen und Monitoring starten.

### OpenWrt

Die [OpenWrt-Paketanleitung](packaging/openwrt/README-OpenWrt.txt) beschreibt Installation, Upgrade, USB-/UUID-Prüfung, Selbsttest, Dienstverwaltung und Rollback. Sie ist vor Änderungen am Host vollständig zu lesen.

- Externen ext4-Datenträger, Datenverzeichnis und Mount-Identität prüfen.
- Vor Updates den Dienst stoppen und Daten, Schlüssel, Dienstkonfiguration und bisheriges Programm offline geschützt sichern.
- Neue Version getrennt ablegen; bestehende INI, Daten und Credential-Schlüssel erhalten. Keine erneute Initialisierung bei einem regulären Upgrade.
- Service-Preflight und native Start-/Stop-Prüfung durchführen; erst nach Abnahme Boot-Aktivierung vornehmen.

Ein In-place-Downgrade mit neuerer History-Cold-Struktur ist nicht qualifiziert. Integriertes Cold-/V3-Backup und Restore sind weiterhin nicht vollständig qualifiziert. Keine produktive Rücksicherung ohne gesonderte Prüfung.

## Wie Ergebnisse zu verstehen sind

- PHY-Linkrate ist keine gemessene Nutzdatenrate. Hersteller-Messzeit und Aktualisierungskadenz sind nicht generell nachgewiesen.
- Ein erfolgreicher Basisabruf ist kein Nachweis eines gesunden Mesh oder direkter Authentifizierung aller Repeater.
- Fehlende, nicht geprüfte, widersprüchliche oder veraltete Evidenz darf nicht als Nullwert oder Erfolg interpretiert werden.
- Richtungen, Link-Identitäten, Funkkontexte und Quellenautorität bleiben getrennt. MLO-/MLD- und alternative Uplink-Quellen sind nicht pauschal qualifiziert.
- Die ältere experimentelle M06-Auswertung ist nicht die Grundlage der aktuellen Soll/Ist-Ampel. Eine historische Startup-Vorschau ist keine Live- oder Recovery-Evidenz.
- Reconnect ist eine bewusst ausgelöste, begrenzte Aktion für geeignete Endgeräte; keine allgemeine Firmware- oder MLO-Kompatibilitätsgarantie.

## Historie und Datenschutz

Seit v0.9.9 nutzt History V3 ausschließlich den vorhandenen V2-Bestand als kanonische Historie. V1-only-Daten werden nicht ausgewertet; der alte Bestand bleibt unverändert. Gültige frühere V2-Importe bleiben erhalten. Aufbewahrung und Speichergrenzen sind keine Garantie einer lückenlosen Historie.

FMHC arbeitet lokal. Zugangsdaten bleiben serverseitig geschützt (Windows DPAPI bzw. ausdrücklich eingerichteter OpenWrt-AES-GCM-Provider). Historische Messdaten sind nicht allein dadurch verschlüsselt. Bereinigte Berichte und private lokale Roh-Evidenz sind getrennte Exportarten. Pseudonymisierte Daten sind nicht anonym.

**Keine Zugangsdaten, privaten IP-/MAC-Adressen, Schlüssel, unbereinigten Supportdaten oder realen Messdaten in Git veröffentlichen.**

## Sicherheit

- Browser-Webinterface: HTTP mit eigener Anmeldung; ausschließlich im vertrauenswürdigen privaten Netz betreiben. Loopback bevorzugen, keine WAN-Portweiterleitung. HTTP verschlüsselt weder Passwort noch Sitzungsdaten.
- FRITZ!-Gerätezugriff: HTTPS mit geprüften Zertifikaten oder bestätigtem SHA-256-Pin; Geräte-HTTP nur ohne Zugangsdaten. Automatische Zertifikatsannahme nur nach ausdrücklicher Risikoentscheidung und nicht als unabhängiger Identitätsnachweis.
- Normale Discovery und Monitoring sind lesend. Aktive Durchsatzexperimente und Reconnect besitzen getrennte Freigabe- und Sicherheitsgrenzen. Keine automatische Dienstaktivierung oder Router-/Repeater-Neustarts.
- Sicherheits-, Trust-, Freshness- und Identitätsprüfungen dürfen nicht zugunsten der Darstellung oder Performance umgangen werden.

## Projektstatus und nächste Schritte

Die v0.9.x-Arbeitsphase [#80](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/80) wurde auf ausdrückliche Eigentümerentscheidung abgeschlossen. [PR #95](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/pull/95) integrierte v0.9.17 CP1 in main; [PR-CI](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/actions/runs/52839390089) und [Main-CI](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/actions/runs/52867620196) waren erfolgreich. Individuell ausstehende native Qualifikationsnachweise bleiben in den Abschlusskommentaren dokumentiert. CI-Erfolg ist keine vollständige Produktabnahme.

Ausgewählte Folgearbeiten (keine Implementierungsfreigabe oder Zielversion):

| Thema | Issue |
|---|---|
| Historienperformance und zyklusunabhängiger Zugriff | [#93](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/93) |
| Allgemeine UI/UX-Konsistenz | [#94](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/94) |
| Einstellungszentrale | [#96](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/96) |
| Analyse- und Diagnosezentrale, kontinuierliche Ergebnisdarstellung | [#97](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/97) |
| Retention und Backup/Restore | [#33](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/33), [#35](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/35) |

Der tatsächliche aktuelle Backlog und die Freigaben stehen in GitHub Issues, nicht in dieser Übersicht.

## Dokumentation und Entwicklung

| Dokument | Zweck |
|---|---|
| [INITIAL_PROMPT.md](docs/INITIAL_PROMPT.md) | Verbindlicher Einstieg für neue Entwicklungs-Chats; aktuelles GitHub rekonstruieren |
| [AGENTS.md](AGENTS.md) | Entwicklungs- und Sicherheitsregeln |
| [Development Guidelines](docs/DEVELOPMENT_GUIDELINES.md) | Engineering, Test-first und Validierung |
| [GitHub How-To](docs/GITHUB_HOWTO.md) | Issues, Rolling Ledger, Git-Operationen |
| [Release Process](docs/RELEASE_PROCESS.md) | Qualifikation und Veröffentlichung |
| [Rolling Comment Template](docs/templates/WORK_PATH_ROLLING_COMMENT.md) | Aktives Issue-Ledger |
| [Build Reporting](docs/BUILD_DEPLOYMENT_REPORTING.md) | Build- und Deployment-Berichte |
| [HANDOVER.md](HANDOVER.md) | Projektindex; historische Angaben gegen aktuelle Refs/Issues prüfen |
| [ROADMAP.md](ROADMAP.md) | Phasen und Abnahmekriterien |
| [CHANGELOG.md](CHANGELOG.md) | Versionshistorie |
| [Capability Discovery](docs/CAPABILITY-DISCOVERY.md) | Untersuchungsplan |
| [Diagnostic Bundle](docs/DIAGNOSTIC_BUNDLE.md) | Diagnoseexport |
| [Historische README](docs/archive/README-before-v0.9.17-refresh.md) | Unverändertes Entwicklungsjournal vor der Neustrukturierung; keine aktuelle Betriebsanleitung |

Die archivierte README bewahrt die früheren CP-/M-Meilensteine, technischen Entscheidungen, Herstellerreferenzen und damaligen Betriebsanleitungen vollständig. Aktuelle Paketdokumentation und verifizierte GitHub-Evidenz haben Vorrang.

## Lizenz und Herstellerbezug

Eigenständiges Projekt ohne Verbindung oder Unterstützung durch den FRITZ!-Hersteller. Öffentliche Repository-Einsicht ist erlaubt; FMHC ist **nicht Open Source**. Keine zusätzlichen Nutzungs-, Änderungs- oder Weiterverbreitungsrechte am eigenen Code oder an Binärdateien über die in [LICENSE](LICENSE) genannten Grenzen hinaus. Drittkomponenten unterliegen ihren jeweiligen Lizenzen ([THIRD-PARTY-NOTICES.txt](THIRD-PARTY-NOTICES.txt)).

Herstellerreferenz: [FRITZ! Interfaces](https://fritz.com/en/pages/interfaces).
