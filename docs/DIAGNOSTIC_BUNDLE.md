# FMHC-70 — Diagnose-ZIP (Schema 1, Entwicklungsstand)

Der bestehende Button **Daten exportieren** erzeugt im Browser eine ZIP-Datei.
Der Export ist lesend, verwendet die bestehende Authentifizierung und löst keine
zusätzlichen Router-/AP-/Endgeräteabfragen aus. Das Archiv enthält private
Netzwerkdaten und darf nicht in öffentliche Issues oder Logs kopiert werden.

| Datei | Inhalt und Zeitbezug |
| --- | --- |
| manifest.json | Schema, Exportzeit, Run-IDs von Browser und Backend, Hinweis auf private Daten |
| dashboard.json | Beim Klick gerenderte Evidenz, originale Anzeigenamen und IPv4, Soll-/Ist-Bewertungen, geladene Zeitreihen, Auswahl, Filter und Aktionen der Geräteliste |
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
`inventory.limited` dokumentiert die Begrenzung. Keine gespeicherte
Vollhistorie, sondern die im Dashboard verwendeten Fenster und bereits
geladenen Detailzeitreihen. Beim Snapshotwechsel stimmen Browser- und
Backend-Run-ID möglicherweise nicht überein; keine Gleichsetzung.
Fehlende Quellbelege werden nicht aus anderen Merkmalen erraten.

Der Backend-Snapshot wird auf 16 MiB, die ZIP-Eingaben im Browser auf 32 MiB
begrenzt; bei Überschreitung expliziter Fehler, keine teilweise ZIP.
ZIP-Deflate im Browser, wenn unterstützt; ansonsten ZIP-Store mit CRC32.
Keine Zugangsdaten, PINs, Session-Cookies, CSRF-Tokens, raw SOAP/HTTP oder
Credential-/Key-Dateien; kontrollierte Typen statt generischer Speicherdumps.
Bestehende bereinigte Expertenexporte bleiben in diesem Checkpoint unverändert.
Der vollständige Export-/Log-Audit und native Abnahme sind noch offen.
