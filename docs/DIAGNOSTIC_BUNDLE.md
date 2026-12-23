# FMHC-70 — Diagnose-ZIP (Schema 1, Entwicklungsstand)

Der bestehende Button **Daten exportieren** erzeugt im Browser eine ZIP-Datei.
Der Export ist lesend, verwendet die bestehende Authentifizierung und löst keine
zusätzlichen Router-/AP-/Endgeräteabfragen aus. Das Archiv enthält private
Netzwerkdaten und darf nicht in öffentliche Issues oder Logs kopiert werden.

| Datei | Inhalt und Zeitbezug |
| --- | --- |
| manifest.json | Schema, Exportzeit, Run-IDs von Browser und Backend, Hinweis auf private Daten |
| dashboard.json | Beim Klick gerenderte Evidenz, originale Anzeigenamen und IPv4, Soll-/Ist-Bewertungen, geladene Zeitreihen, Auswahl, Filter und Aktionen der Geräteliste |
| history-window.json | Exakte noch gespeicherte Eingabe-Records zu den gerenderten und Backend-Frame-Run-IDs; fehlende IDs mit Reason-Code; max. 8 MiB / 40 IDs |
| backend.json | Aktueller Backend-Snapshot, Netzwerk- und Watch-Views, vollständige normalisierte Client-Zeilen inkl. Assoziationsprüfungen, getrennte beobachtete Netzwerkidentität, Aufnahmegründe, Reconnect-Audit, Collector-/Peer- und Health-Evidenz, lokale API-Sicherheitsereignisse und Historienstatus |

Für eine nicht zugeordnete TV-Identität: über `network.rows` bzw. `client_rows`
die technische Client-ID ermitteln, über `node_uid` den Quellknoten in
`inventory.nodes` und dazugehörige `inventory.links` korrelieren. Die original
beobachtete IP ist keine qualifizierte Diagnoseadresse oder Freigabe. Bei der
Aufnahme in das Monitoring sind `enrollment_reasons` die gleichen Prädikate wie
`can_enroll`. Reconnect-Ausführung und reine Diagnose bleiben getrennt:
`network.rows[].reconnect`, `client_rows[].reconnect_eligible`,
`dashboard.json:network_actions` und `reconnect_audit`.

Grenzen: 512 Quellknoten, 4096 IP-/Interface-Einträge und 4096 Link-Einträge;
`inventory.limited` dokumentiert die Begrenzung. Keine unbegrenzte Archivhistorie, sondern die im Dashboard verwendeten Fenster,
deren noch gespeicherte Eingabe-Records und bereits geladene Detailzeitreihen. Beim Snapshotwechsel stimmen Browser- und
Backend-Run-ID möglicherweise nicht überein; keine Gleichsetzung.
Fehlende Quellbelege werden nicht aus anderen Merkmalen erraten. Die letzte
belegte AP-Zuordnung pro stabiler Client-ID ist als eigener, auf 512 Einträge
begrenzter Prozesscache mit Run, Zeit und Konfigurationsscope enthalten.
Nach Prozessneustart nicht vorhanden; niemals Grundlage einer Aktion.

Der Backend-Snapshot wird auf 16 MiB, die ZIP-Eingaben im Browser auf 32 MiB
begrenzt; bei Überschreitung expliziter Fehler, keine teilweise ZIP.
ZIP-Deflate im Browser, wenn unterstützt; ansonsten ZIP-Store mit CRC32.
Keine Zugangsdaten, PINs, Session-Cookies, CSRF-Tokens, raw SOAP/HTTP oder
Credential-/Key-Dateien; kontrollierte Typen statt generischer Speicherdumps.
Bestehende bereinigte Expertenexporte bleiben explizit separate
Projektionen; das Standard-ZIP enthält Originalidentitäten. Native Abnahme
und die verbleibenden Lücken sind offen.

## Export- und Protokollinventar (Codeaudit)

| Pfad / Quelle | Schema, Grenze und Schutz | Abdeckung im neuen Paket |
| --- | --- | --- |
| Dashboard-Export, `dashboard2.js:evidence` | Schema 1; früher generische Gerätenamen, ausgewählte Felder; renderbezogener Run | Original-Anzeigenamen, IP, UI-Entscheidungen; korrespondierende Backend-DTOs |
| `/api/clients/snapshot`, `app.js:clientExportProjection` | ClientSnapshot v1, max 512 Zeilen; AP-Namen und Revision früher entfernt, Query/Adresse intern | Retained NetworkClients einschließlich privater Identitäts- und Linkprojektion, separat gerade im Browser vorhandener angeforderter Snapshot (soweit API-DTO verfügbar) |
| `/api/export/collector` | CollectorCycle, an aktuellen Run gebunden, operation-/query-/Zeitbudget | Collector, Peer-Service-Audit, Peer-Diagnostics |
| `/api/export/peer-qualification`, `/api/export/extended` | Separate RunKinds, jeweils nur aktuelle passende Resultate | Resultat, falls noch vorhanden; null sonst |
| `/api/export/telemetry` | Normalisierte Batch mit Snapshot und Events; Run-ID, keine freien Rohpayloads | Batch und Dashboard-Frames |
| `/api/export/json`, `/api/export/markdown` | Bereinigtes Report-Modell, Markdown daraus abgeleitet | Typisierter bereinigter Report, nicht als doppelte Markdown-Datei |
| `/api/export/local` | Explizit bestätigter LocalEvidence-Export; lokale Mesh-/Inventar-/Namensprojektion | Relevante Identitäten und Links aus eigener typisierter Quelle; keine generischen RawMessage-Dumps |
| Reconnect-Export, `dashboard2.js:reconnectProjection` | Schema 1, feste Trace-Vokabulare; Audit 128 Aktionen, separate Diagnoseeinträge | Aktuelle UI-Gates, einzelne Discovery-Prüfungen, Audit, vor/nach Evidenz, Ablauf-/Cooldown-Kontext |
| AD01, `app.js:ad01-export` | Begrenzter expliziter aktueller Test, Run/Scope, Ergebnis | Letzte im Backend vorhandene AD01-View; keine neue Probe |
| `/api/export/history`, `history.Store.ExportRecentContext` | Letzte 20 Records, zusätzlich 8 MiB, Truncated-Flag; dieselbe Eingabebegrenzung wie `refreshHealthLocked` | Verwendete gerenderte Frames, Health-Resultat, Store-Status; exakte erhaltene Eingabe-Batches per Run angefordert, nicht mehr vorhandene Records mit Grund; separater History-Export bleibt möglich |
| `/api/history/range`, `history2-export` | 1024 Katalogeinträge, 512 Gruppen, 200 Punkte, 5 s Scanbudget; Rollup-/Trunkierungsmetadata | Geladene passende Dashboard- und Expert-Range; kein neuer History-Scan |
| `/api/history/archive`, `/api/history/policy` | Verwaltungs-/Aufbewahrungspfad, kein Render-Export | Store-/Archivstatus; vollständige Archive separat |
| `/api/export/security` | Ring mit 256 Events, kontrollierte Endpoint-/Browser-/Origin-Kategorien | Ring einschließlich Source-IP, Zeit und Reason; keine Header/Cookies |
| OpenWrt-Service, `cmd/fmhc/main.go`, `packaging/openwrt/fmhc-service` | stdout/stderr/procd, Startup-/Mount-/Shutdown-Reason-Codes, außerhalb des Backend-Snapshots | Teilweise Status im laufenden Prozess; vergangene procd-/OS-Logs nicht verfügbar, keine unkontrollierten logread-/Shell-Aufrufe |
| Watch-Historie, `watch_history.go` | Geschütztes Book, max 96 KiB / 128 geschlossene Episoden / 30 Tage | Book und Zustand, aktuelle Watch-Projektion |

## Gap-Matrix

| Befund | Status im Entwicklungsstand |
| --- | --- |
| D01/D03/D04 | Standard-ZIP enthält echte Anzeigenamen, AP-Namen und Profilrevisionen |
| D02 | Original-IP/MAC sowie Quell-UIDs für retained Inventory; stabile Pseudonym-IDs bleiben Korrelationsschlüssel; unzulässige UID-Formen fehlen explizit |
| D05 | Beobachtete IPv4 separat von qualifizierter Adresse; auch bei gesperrter Aktion verfügbar; nicht als Ziel verwendbar |
| D06 | AssociationChecks und Watch-/Reconnect-Prädikate im ZIP; Aufnahmegründe im UI |
| D07 | 20 Records bzw. 8 MiB belegt; verwendete Fenster und Limits im Export. Keine unbegrenzte Historienkopie |
| D08/D10 | Backend-/UI-Gates, Regeln, Status und Resultate enthalten; nicht mehr erhaltene Health-Eingabe-Batches, ältere Laufzeitlogs und nicht mehr vorhandene manuelle Discovery-Quelle bleiben Lücken |
| D09 | Kandidaten-/ungültige Eigentümer-Linkrecords und Ablehnungsreason getrennt von operativer Zuordnung; frühere Rohsnapshots außerhalb Aufbewahrung nicht rekonstruierbar |
| Native Fälle | Synthetische Fälle und Leaks getestet. Reale Hisense-/LG-Ursache nicht behauptet. Windows/OpenWrt- und Ressourcenabnahme erforderlich |

Verwandte Issues: #23/#32/#51 (Quellen), #57 (Aktionsverträge), #60
(Performance), #61 (Dauerbetrieb). Kein neuer Netzwerkabruf oder Eingriff
in laufende Qualifikation; CPU/RAM-Messung am 7362 SL bleibt Teil der Abnahme.
