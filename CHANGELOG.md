## v0.10.10 – Entwicklungskandidat (2027-01-02)

- #99: Einmalige Beschriftung der nicht zugeordneten Endgeräte in der Kompakt-Topologie.
- #99/#100: Updateereignisse nach expliziter Job-ID verdichtet; einzelne Prüfungen und nicht zuordenbare Ereignisse bleiben separat, Rohdatenexport unverändert.
- #99: Native HTML-Formularanmeldung mit CSRF-Schutz, unveränderten Sitzungs-/Rate-Limits und bestehendem JSON-API. Reale Passwortmanager-Abnahme (Chrome, Bitwarden) auf OpenWrt ausstehend.

## v0.10.9 – Entwicklungskandidat (2027-01-02)

- #99/#100: Dienststopp bis zu 30 Sekunden nachprüfen; nur eindeutige Prozessabwesenheit erlaubt Versionswechsel. Fehlercode und ggf. Exitcode bleiben auch bei Rollback erhalten.
- Persistenter Schritt-Audit (Start, Erfolg, Fehler, Dauer, Build und Job), einschließlich Rollback; Download-/Vorbereitungsschritte im begrenzten lokalen Verlauf. Aktueller Diagnoseexport; Authentifizierungsverlust ist kein Erfolgsnachweis.
- Erstinstallation per bestehendem Deployment-Skript, anschließend Web-Update von v0.10.9 auf einen neueren Build nativ testen. Kein Main-Merge.

## v0.10.8 – Entwicklungskandidat (2027-01-02)

- #99 P1: Speicherinventur zählt aktive und archivierte Update-Staging-Verzeichnisse einschließlich verschachtelter Go-Lizenzen; separate begrenzte Tiefe nur für diese Struktur, Scanfehler von Budgetlimit getrennt. Keine Löschung oder Migration.
- #99 P2/P3: Login ohne unnötige Scrollbalken, kompakter mobiler Header und Tastatur-Viewport; Updateprüfung unterscheidet sechs evidenzbasierte Zustände, prüft Paketbestand/Metadaten und zeigt nachvollziehbare tatsächliche Branch-Quellen sowie CP.
- Native OpenWrt-/iPhone-Abnahme ausstehend; #108 separat, kein Main-Merge.

## v0.10.7 – Entwicklungskandidat (2027-01-01)

- #100 A / #99: OpenWrt-Web-Updater mit automatischer GitHub-Branchliste, Versionsvergleich und einer Bestätigung für Download, SHA-256-Integritätsprüfung, Monitoring-Stopp, Dienstwechsel und erneute Anmeldung. Keine separate native Qualifikationsdatei oder Signaturpflicht für diesen Entwicklungsablauf; HTTPS und Prüfsummen aus dem ausgewählten, gepinnten Repository-Stand sind keine unabhängige Signatur.
- Bestehendes USB-Staging, Journal, Helper, kontrollierter UCI/procd-Wechsel und Readiness/Rollback bleiben erhalten. Fortschritt aus tatsächlichen Phasen; bei Dienstausfall neutral auf Wiederverbindung warten. Kein automatischer Backup-Schritt.
- Native Abnahme: v0.10.7 zunächst per bestehendem Deployment bereitstellen, dann Web-Update auf einen neueren Build testen. Kein Main-Merge und keine offizielle Release-Freigabe.

## v0.10.6 – Entwicklungskandidat (2027-01-01)

- #105: explizite Stichproben-Grenzen für überlappende historische Randperioden; neue Verdichtung begrenzt auf fünf Minuten, vorhandene Perioden unverändert. Native Ressourcenqualifikation offen.
- #94/#96: Initialtopologie, Bewertungsabdeckung, kompaktere Vertrauenshistorie, Radio-Auswahl und Sicherheitsdiagnose.
- #100: Updateereignisse kompakt gruppiert, geschützte Client-Historien in Readiness berücksichtigt, zusätzliche Archivierungssperre während Dienstwechsel. Signed Catalog, native Installations-/Rollback-Abnahme und vollständiger Scope-Audit bleiben separate offene Gates.

## v0.10.5 – Entwicklungskandidat (2027-01-01)

- Mesh-Gesamtstatus und kompakte historische Dialoge; serverseitiger Monitoring-Sitzungsbeginn und -dauer.
- Einstellungen: getrennte Status-/Parameterbereiche, diskrete Experten-Slider, verständliche Vertrauens- und Speichergrenzen, Mesh-Rücksetzung im Mesh-Management.
- OpenWrt-Updater: verständliche Katalogfehler und geschützter, begrenzter Updateprüfungs-/Vorgangsverlauf; bestehende Installations- und Signaturgates bleiben bestehen.
- Technische CI, native OpenWrt-Abnahme und signierte Katalogpublikation sind getrennte Gates. Der signierte Katalog bleibt bis zum freigegebenen Workflow und Signaturlauf unveröffentlicht.


## v0.10.4 – Entwicklungskandidat (2027-01-01)

- #94/#99: RSSI-Zonen in Achsenrichtung, eigene Signalqualitäts-Spalte mit konservativem Symbol, zentrierter AP-Donut mit geometrischer Textanpassung, Status-Kriterien und Verlauf in separaten Karten, kompakte Aktionsspalte und Monitoring-Statistik mit gruppierten Kennzahlen, Budget- und Ressourcenbalken sowie Phasenvergleich.
- #96: Einstellungen behalten Entwürfe während gleichbleibender Profilrevision, Aliaslisten werden aktualisiert; Speicheraktionen sind an gültige Änderungen gebunden. Bei externer Revisionsänderung wird der Entwurf ausdrücklich verworfen.
- #100 A: bestätigte Paketprüfung zeigt tatsächlich geschriebene Bytes und separate Verifikationsphase. Authentifizierter Fortschrittsendpunkt; Installation bleibt gesperrt.
- #94/#96: Gemeinsame historische Detail-Accordions, belegte lesende Diagnose getrennt von Ausführung, Exporticon, strukturierte Periodendetails mit gemeinsamer neutraler RSSI-Skala und Rücknavigation, strukturierte Webserver- und Monitoring-Kennwerte. Native Layoutprüfung noch offen.
- #60: Startup-Finalisierungszeit getrennt von Archivvalidierung messen; exakte ASCII-Prüfung der Archiv-IDs statt regulärer Ausdrücke, zusätzlich Dateideskriptor-/Identitätsprüfung. Keine Integritätsprüfung entfernt. Isolierter amd64-Benchmark 672,7 vs. 50,55 ns/ID; kein OpenWrt-Startzeitnachweis.
- #100/#64: persistentes USB-Journal mit exklusiver Sperre und fsync, begrenzte hashgeprüfte Extraktion in neues privates Staging, Rollback-Orchestrierung mit Fehlergrenzentests, konkreter UCI/procd-Adapter (simulierter Befehlsvertrag), tatsächliche MIPS-ABI-Prüfung sowie prozessgebundene Startup-Readiness. Kein aktivierter unabhängiger Helper oder realer Dienstwechsel; UI-Installation bleibt gesperrt.
- #100/#64: dauerhaft vorbereiteter, nicht ausführbarer USB-Job mit erneuter Hash-/ELF-Prüfung, separater authentifizierter Installationsbestätigung, persistentem Status und expliziter Archivierung. Ein unabhängiger, per eigener Prozesssession gestarteter Helper nutzt die vorhandene UCI-/procd-Steuerung: Dienst stoppen, neuen Slot auswählen, Dienst starten, exakte Startbereitschaft prüfen bzw. zurückrollen. Startschutz im Service-Launcher gegen unterbrochene Transaktionen. Native Freigabe ist an das exakte Vorgänger-/Ziel-Buildpaar, Paketdigest und qualifizierte Ressourcen-/Startzeitgrenzen gebunden; keine automatische Freigabe.
- #94/#96: einheitliche Einstellungsüberschriften mit Symbolen, sichtbare technische Perioden, responsive Zeitachse und Zeitraum-Erweiterung bei leerem Reconnect-Verlauf. #60: Wiederverwendung der Scan-Dateimetadaten mit Identitäts-/Größenprüfung des geöffneten Deskriptors; Regressionstest für ausgetauschte Datei. #100: Installationsfortschritt aus persistiertem Jobstatus, Wiederaufnahme der Statusanzeige nach Browser-Neuladen, keine Wiederholung der Installationsanfrage.
- **Abnahmegrenzen:** native UI-, Performance-, Lifecycle-/Recovery- und Schemaqualifikation sowie echte Katalogsignierung bleiben offen. Versionsarchiv für technische CI-Kandidaten getrennt von signiertem Updatekanal und Installationsfreigabe.

## v0.10.3 – Entwicklungskandidat, Teilstand (2026-12-31)

- #94: Overall-Bewertung von unbekannten Einzelkomponenten getrennt; kritische und Warnzustände behalten Vorrang; fehlende aktuelle Infrastruktur-Evidenz verhindert Grün. Bewertungsabdeckung separat.
- #94: direkte Aufnahmeaktion statt synthetischem Entfernen-Profil in der lokalen Topologie; redundanter Stift entfernt, gemeinsame Aktionsspalte begonnen, AP-Aliasauflösung und RSSI-Qualitätsskala gemeinsam genutzt; Statistik-Icons und neutrale Erfolgsdarstellung.
- #60: Cold-History-Index aggregiert validierte Tagesmetadaten ohne Sortierung/Materialisierung der Eintragsliste; unveränderte Authentifizierung, Duplikat- und Integritätsprüfung. Native Messung und qualifizierter Vorher-/Nachher-Vergleich offen.
- **Nicht vollständiger Scope:** #94/#96 Rest-Audit, native UI-/Performance-Qualifikation und #100/#64 transaktionale Installation, Helper, Rollback und reale Signierung offen. Installation bleibt gesperrt. Kein Release, keine Änderung an main oder Gerät.

## v0.10.2 – Entwicklungskandidat (2026-12-31)

- FMHC-94: AP-Beobachtungen vor RSSI, proportionaler AP-Anteil einschließlich unbekannt, 10-dBm-Skala, getrennte Vergleichskarte, gemeinsame Abstände und Historienaktions-/Kennzahlenicons. Datenbasis am Ende; Kriterienfarbe nach bestehender Einstufung.
- FMHC-96: Aufbewahrung nur bei gültiger tatsächlicher Änderung speichern, Navigation bei Entwurf warnen, Standard-Kennwort-Sichtbarkeit und Trust-Ereignisstatus.
- FMHC-100 A: Branch-Prüfung per authentifizierter POST-Anfrage; bestätigte Prüfung des vollständigen signierten Pakets auf dem verifizierten USB-Datenträger, ohne Extraktion oder Installation. Unabhängiger Installer, Rollback, reale Signierung und native Abnahme bleiben offen.

## v0.10.1 CP2 – Entwicklungskandidat (2026-12-31)

- FMHC-100 A: bereitgestellten Ed25519-Prüfschlüssel eingebettet; stabiler Kanal
  und explizit gewählter Entwicklungsbranch mit signierter Branch-Bindung.
- Updateprüfung zeigt Checkpoints und sperrt Downgrades sowie widersprüchliche
  Builds mit gleicher Versions-/Checkpoint-Kennung.
- Geschützter Main-Signierworkflow prüft Branch-, Commit-, CI- und
  Originalartefakt-Identität vor der Signierung; private Schlüssel werden
  ausschließlich im geschützten Environment verwendet.
- CI für alle Branches. Veröffentlichung der signierten Metadaten separat
  nach Freigabe. Installation, Rollback und native Abnahme weiterhin offen.

## v0.10.1 CP1 – development checkpoint (2026-12-31)

- FMHC-94: wider monitoring statistics, independent donut layout, RSSI reference
  scale, shared SVG status symbols, stable filter overlay and toolbar spacing.
- FMHC-96: directly visible storage limits, integer MiB input and API validation;
  legacy values remain unchanged unless explicitly replaced. Administrator password
  visibility control integrated into the fields.
- FMHC-100 A: Ed25519 signed, bounded OpenWrt update metadata verification;
  manual authenticated update check and guarded publishing workflow. A real trust
  anchor, independent install/rollback helper, download/staging and native safety
  qualification remain outstanding. No automatic installation or stable release.

## v0.9.17 CP1 – FMHC-80 final 0.9.x patch candidate
## v0.10.0 CP1 – Entwicklungskandidat (#99)

- UI: lokale Uplink-Statusableitung, schematische Startup-Topologie, Segmentumschalter, Overall- und Historienlayout, kompakte Gerätesuche und Einzelauswahl.
- Einstellungen: Kategorien Allgemein, Sicherheit und System, kompakte Monitoring-Eingaben, gefilterte Vertrauenshistorie.
- Native Abnahme ausstehend; Restpunkte und technische Qualifikation siehe #99.

- Fix Soll editor visual viewport positioning and lock background scrolling; preserve draft/save and native zoom behavior.
- Mesh overall outlined status badge, compact heading, continuous 2px topology border and grouped status details.
- Full-width startup preview, compact directional technical matrix, integrated connection group headings.
- Separate historical status, RSSI range/AP distribution and reconnect audit presentations; explicit selected versus observed time bounds, no interpolation or new reads.
- Readable regular/all-cycle duration grids, with startup clearly separated.
- Native OpenWrt/iPhone qualification and #80 integration gates remain pending. No new history storage, peer defaults or network operations.

## v0.9.16 CP1 – FMHC-80

- Mesh overall status based on existing individual link and monitored-client assessments; thin frame and on-demand details, no subtree propagation.
- Split network inventory into independently collapsible observed/not-established connection groups. Unknown or historical evidence does not establish a current connection.
- Move expert data, history, latest links, Soll observations and run status to diagnostics; retain existing actions and data.
- More compact mobile connection checks, viewport-bounded Soll editors, compact topology spacing and reorganized monitoring statistics.
- Preserve stored Soll targets when a manufacturer link ID changes; surface unresolved previous identifiers rather than silently applying a rule to an unproven interface. Automatic reassignment remains pending identity evidence.
- No new polling, persistence, history migration or peer-budget defaults. Native acceptance, performance comparisons and independent recovery qualification remain open.

## v0.9.15 CP1 – FMHC-80

- Freshness: retain the last qualified completed acquisition during subsequent collection, bounded by the existing freshness gate.
- Live infrastructure Soll/Ist reevaluation after saving; explicit requirement mismatch is red, independent of health.
- Mobile dialog sizing/focus, centered navigation, compact spacing, Testlauf and confirmation palette.
- Separate startup from slowest regular cycle, label resource bars and add statistics close control.
- Fetch the protected, presentation-only startup topology before a first run ID exists; retain rooted observed infrastructure subset and qualified band labels.
- Native OpenWrt acceptance remains pending.

## 0.9.13 CP1 – OpenWrt patch candidate (FMHC-80)

## v0.9.14 CP1 – FMHC-80

- Mesh-Sollvergleich: gerichtete qualifizierte Sollwerte; nicht gesetzte Vorgaben und Gegenrichtung nicht im Nenner; Health weiterhin unabhängig.
- Kompakte Statussymbole, dezenter Stift, seitlicher Klappbereich, Legenden-Popover, Navigation mit Symbolen, responsive Soll/Ist-Tabellen.
- FMHC-Bestätigungen für Abmeldung und Neustart; Reconnect-Dialog mit Soll/Ist, ausdrücklicher Risikoannahme und konservativer weiterer Bestätigung bei unbekannter Nutzung.
- Geschützter, begrenzter Infrastruktur-Snapshot für Startup, nur bei Strukturänderung; keine Live-/Safety-Evidenz.
- Getrennte Historienwartezeit und reguläre Dauerstatistik, erster Health-Durchlauf, restliche Zykluszeit, begrenztes WLAN-Fehlerfenster und Parsing-Restbudget; keine zusätzlichen Polls.
- Native Abnahme, genaue Performance-/History-Optimierung und isolierte Recovery-Tests noch offen.

- Collector phase wall-time and bounded recent statistics; list admission/coverage diagnostics, configurable peer-operation limit (32–96, step 8; default 48, query limit 16, worker/budget defaults unchanged). New protected preferences V3 falls back to V2/V1; history validation accepts up to 96 operations. Rollback to older executables may reject cycles above 48; keep pre-upgrade backup and qualify before raising the limit.
- Reworked bounded WLAN-list scheduling: individual read and parse deadline, continuous admission, central reservations, terminal cancellation and join; no primary/list overlap.
- Reduce raw-object JSON re-encoding on canonical compact fields; legacy fallback for unusual keys/content. No raw-data migration or source promotion.
- Reconnect protected write/readback compares serialized content; errors remain fail-closed and startup reloads the persistent audit. Positive diagnostic presentation, no invented band/AP transition.
- Publish monitoring state before dashboard synchronization; preserve prior view on transient transport errors. Gear icon, compact inline uplinks, responsive AP detail, existing Soll editors and combined view/zoom controls.
- Guarded OpenWrt service restart requests use the existing graceful shutdown and procd respawn; authenticated confirmation, critical-operation exclusion, bounded browser reconnection. Native procd lifecycle, resource qualification, and full UI acceptance remain open.

## 0.9.12 CP1 – OpenWrt monitoring and compact UI (FMHC-80, native acceptance pending)

- Configurable peer workers (1–5) and extra budget (8–15 s), default 2/8, bounded distinct-device primary pool; existing operation/query/parent deadline, trust and join gates retained. Saved preferences use a protected V2 sidecar with legacy fallback; rollback uses the unchanged V1 settings.
- Last completed peer sample reports actual logical operations, success/failure/abort/unknown counts, effective budget, duration and worker peaks. Bounded session statistics add slowest-cycle context, budget-stop count, Linux process CPU/RSS and system CPU/RAM samples. First CPU interval and absent OS sources remain unavailable.
- Compact nested topology with horizontal branches, simple link summaries and established infrastructure icons; compact navigation/action icons, accessible labels, legend toggle and no ineffective compact zoom. Validation success auto-dismisses after 12 s; matching transient status error clears on recovery.
- Reuse bounded buffers for verified history reads and archive startup reads; original verification and record schema remain unchanged. Separate ZIP creation and download-start timing in the UI (not disk-write completion). Actual performance gain requires native measurement.
- Deferred by owner: Health reference continuity. Native comparative qualification, archive/diagnostic speed target, full historical coverage/range export, backup/restore and other individual #80 acceptance gates remain open.

## 0.9.11 CP1 – OpenWrt follow-up (FMHC-80, native acceptance pending)

- Password-manager form semantics; persisted peer cache, parallelism and cadence defaults (cache/parallel enabled, cadence 1). Existing peer opt-in and ICMP settings unchanged.
- Auto-fit and compact topology, directional width evidence in link details, history launch tiles and contextual timeline; no extra queries.
- Monitoring statistics, explicitly labelled retained report during collection, and a single shortened pause after a successful stale acquisition; original freshness and reconnect safeguards remain unchanged.
- Pending: native acceptance, precise session performance/resource evidence, full history/backup/restore qualification and remaining FMHC-80 gates.

## 0.9.10 CP1 – History UX and OpenWrt performance (FMHC-80, native acceptance pending)

- Separate on-demand history dialogs for deviations, connection quality and reconnect audit, with local scroll, explicit range/load, cancellation, focus return and no persistent acknowledged result card. German sample-based summaries exclude boundary-spanning periods from exact counts; the raw export keeps them. Reconnect audit rows expose the retained result, completion timestamp and acknowledgement; filter uses the operation start timestamp, including the exact boundary.
- During V3 startup with no append capacity, retain a single acquired result in RAM while validation continues; display passive topology only, explicitly pending persistence, no additional buffered cycles/active actions. Durable append and health/safety gates remain mandatory. Archive progress counts verified files; grouped startup overlap checks avoid redundant reads of the same archive chunk.
- Diagnostic export verifies exact immutable fingerprints and validates record payloads, avoids redundant digest re-encoding, defers retries until after first-pass requests, increases bounded request budgets and reports visible progress/timing. Health window cache weight reflects the retained batch rather than the discarded extended data; exact compressed fingerprints still checked.
- Open: measured V2→V3 native restart/health/export performance, full 20/20 diagnostic completeness, peer defaults and coverage, interval semantics, native reconnect timing/root causes, built-in V3 backup/restore and other FMHC-80 acceptance gates. No legacy V1 modification, no changed recovery policy.

## 0.9.9 CP1 – History V3 / V2-only (FMHC-80, native acceptance pending)

- Owner decision: V2 is the sole canonical history for V3. Previous V1-to-V2 import, comparison and retirement are removed from the runtime. V1-only records are deliberately not included in historical results. Existing V1 files and retired directories are left untouched; valid records already imported into V2 stay in V2.
- Existing V2 hot/cold data, rollup format, startup cache, retention and storage budget remain unchanged. No conversion/rewrite to activate V3; after canonical validation, historical reads are no longer gated on V1. Actual V2 integrity failures and archive duplicates/conflicts retain their existing checks. The budget still accounts for inactive data on disk.
- Status and logs expose `canonical_source=history-v2` / `legacy_v1_policy=ignored` (log: `source=history-v2 legacy_v1=ignored`); obsolete V1 migration state and progress removed. Historical API aliases remain available.
- Regression: conflicting/corrupt V1, V2-only hot/cold, archive duplicate/conflict, restart, export and canonical corruption. Native startup duration and historical availability still require verification; full V3 backup/restore and other open FMHC-80 scope remain outstanding.

## 0.9.8 CP1 – OpenWrt stabilization (FMHC-80, native acceptance pending)

- History V3: verified archive digest disagreements are distinguished from corrupt archives; import continues for other provably independent records, with source retained and unresolved overlaps explicitly counted. Historical queries remain gated until all conflicts are resolved. No unverified data is overwritten or reconstructed.
- Startup: separate raw/rollup/finalization/migration progress and elapsed times, nonblocking status during history finalization, explicit temporary busy response. No integrity gates removed.
- Reconnect: monotonic per-step and HTTP timing plus preflight, dispatch and observation timing. Existing 60-second observation and peer optimization defaults retained until native qualification.
- Standalone Windows deployment helper in scripts/Install-FMHC.ps1: metadata-first ZIP selection, verified payload, offline full data/key/service/release archive with local SHA-256 verification before upgrade; no automatic destructive rollback. PowerShell/native execution and restored-image qualification pending.
- End-device observations: opportunistic bounded cleanup of verified segments entirely older than 365 days; mixed-age, corrupt and inactive scopes remain untouched. No complete retention sweep yet.
- Open: genuine archive overlap resolution, complete built-in V3 backup/restore, native performance and retention qualification. This checkpoint is not a production release.

## 0.9.7 – History V3 (FMHC-80)

- One canonical V2-compatible record per new monitoring run (batch, optional collector and optional ICMP path); topology, live health and history use the same physical store and startup validation.
- Non-destructive V1 import checks Run-ID and canonical batch, including cold partitions; copies unmatched records with original times, retains conflicts and the original source. On complete import the source is atomically retired, not deleted. Explicit historical reads remain unavailable if migration is incomplete; live collection continues if the canonical store is healthy.
- Existing V2 envelope, rollup digests and 365-day USB retention contract unchanged. Protected watch/reconnect journals remain separate. Existing offline backup command is not qualified for cold/unified storage; whole-data-directory offline backup and native acceptance are required before production deployment.

# v0.9.5 CP1 – FMHC-80 Historien- und Peer-Korrekturen (Teilcheckpoint)

## v0.9.6 – Storage-Checkpoint 1 (FMHC-80)

- OpenWrt: V1/V2 behalten verifizierte Rohdateien nach Erreichen der bisherigen Hot-Grenzen byteidentisch in UTC-Tagespartitionen auf demselben USB-Dateisystem (Hardlinks erforderlich). Der bisherige RAM-Index bleibt begrenzt; der kalte Index nutzt authentifizierte Dateinamen, pro Tag geladene Metadaten und Run-ID-Verweise. Unterbrochene Auslagerung wird idempotent abgeglichen.
- Explizite historische Seiten, Bereichsabfragen, Diagnose und jüngste Exporte lesen beide Tiers; 365-Tage-Auswahl, weiterhin begrenzte Abfragebudgets und ehrliche Abdeckung. Alte Daten werden nicht rekonstruiert.
- Gemeinsames 32-GiB-Budget für verwaltete Rohdaten, Archiv-, Cache- und geschützte lokale Dateischreibvorgänge; 10 % verfügbarer USB-Speicher verbleiben. Initiale begrenzte Metadateninventur; konservative logische Dateigrößenrechnung.
- Cold-Retention arbeitet in kleinen Batches; V2-Rohdaten erst nach verifizierter Archivierung entfernen. Archivfehler werden separat gemeldet; bei Kapazitätsgrenze keine jüngeren Daten löschen.
- Verdrängte Reconnect-Einträge vor Hot-Book-Commit geschützt und readback-geprüft archivieren; historischer Abruf bis 365 Tage ohne Geräteaktion.
- Einschränkungen: Legacy-Backup/Restore unterstützt die neue Cold-Struktur noch nicht, blockiert statt unvollständig zu sichern. Vor nativer Installation vollständige Offline-Sicherung des USB-Datenverzeichnisses auf separatem Medium erforderlich, einschließlich lokal geschützter Identitätsschlüssel; kein Downgrade auf ältere Binaries mit aktiver neuer Cold-Struktur. Skalierungs-/Datenträger-/Backup-/Rollback-Abnahme auf OpenWrt ausstehend; keine Freigabe zur Produktion.


- V2-Stundenarchiv: bei Überschreiten des serialisierten Chunk-Limits kleinere Gruppen vollständiger Läufe versuchen, statt das Archiv sofort zu blockieren; Rohdatenintegritäts- und Readback-Gates bleiben erhalten. Einzelne nicht archivierbare Läufe bleiben fail-closed.
- Endgerätehistorie: ältere Beobachtungsperioden vor Verdrängung in identitätsgebundene, geschützte und content-adressierte Blöcke schreiben und zurücklesen; begrenzter expliziter Abruf mit Deduplikation, 365-Tage-Auswahl und transparenter Teilabdeckung. Bestehende Daten nicht rekonstruieren. Keine vollständige Retention-/Backup-/Rollback-Qualifikation.
- Automatische Peer-Pinvorbereitung nur bei explizit automatischer Richtlinie, bestehendem Pin, eindeutigem frischem Mesh-Bezug, fester privater IPv4, Lifecycle-/Revisionsbindung und gemeinsamem Collectorbudget; manuelle/unklare Ziele bleiben unverändert gesperrt. Keine Reconnect-Freigabe.
- Diagnose: letzter blockierender Peer-Audit, verwalteter Trust-View als Fallback, einzelne Monitoring-Phasenzeiten; Historien-JSON mit Build-Version und Source-Commit. OpenWrt-Rohdateien und neue Beobachtungssegmente prüfen die 10%-Dateisystemreserve vor Schreiben.
- **Noch offen:** vollständige 365-Tage-Speicherarchitektur für V1/V2 und Reconnect einschließlich gemeinsamem 32-GiB-Budget, altersbasierter Segmentbereinigung, Wiederanlauf-/Rollback- und nativer Ressourcenqualifikation. Bestehende V1/V2-Retentionlimits unverändert. Kein vollständiger Patch-Abschluss oder Installationsfreigabe.

# v0.9.4 – FMHC-80 Historienexporte und Endgeräte-UX

- Historien-JSONs und Reconnect-Diagnoseexport mit lesbaren lokalen Geräte-/AP-Namen, stabilen Referenz-IDs, Modell soweit verfügbar, Namensherkunft und eindeutigen Dateinamen. Aktuelle Namensauflösung, keine Rekonstruktion historischer Namen oder Geräteabfragen. Nicht auflösbare Identitäten explizit unbekannt.
- Historische Reconnect-Karte bei nachgewiesenem Verlust/Rückkehr und ausschließlich unvollständiger Einstellungsprüfung dauerhaft quittierbar, nur bei qualifiziertem erhaltenem Audit. Ursprüngliches uncertain-Ergebnis, Prüfspur, Export und Sicherheitshinweis unter Historie erhalten. Keine Änderung an Audit-, Ausführungs-, Identitäts- oder Sicherheitsgates. Konkrete Warnungen bleiben sichtbar.
- Einheitliche kompakte Endgeräte-Kopfzeile mit IP, Sollstatus, rechtsbündigen gleich großen Aktionen und stabiler Reihenfolge. Fokus/Tooltips/Editoren erhalten; redundante Status-/unbekannte Werte kompakter, unbekanntes Band deutsch. Historien-Stichprobenbeschriftung präzisiert.
- Keine Änderung an Historienvalidierungsvertrag, Messungen, Retention oder Speicherformat. #81 Zeitreihen/Charts bleibt separat; native Abnahme, Gesamt-Scope und Merge offen.

# v0.9.3 – FMHC-80 Endgerätehistorie / Reconnect-Zeitraum

- Unabhängige geschützte Endgerätebeobachtungen werden auch bei qualifizierten, dauerhaft gespeicherten Monitoringzyklen während der V1-Startvalidierung erfasst; Abweichungsdauer- und Reconnect-Sicherheitsgates bleiben unverändert. Teilweise verfügbare Historienquellen werden getrennt angezeigt.
- Reconnect-Audit mit explizitem Zeitbereich, identitätsgebundenem Filter, tatsächlichem Umfang des gespeicherten Audit-Bestands und AP/Band vorher/nachher. Kein neuer Geräteaufruf. Leeres Ergebnis ist kein Beweis für ausgebliebene Aktionen.
- Historische Ansicht und JSON zeigen tatsächliche Beobachtungsgrenzen, Abweichungsstichproben aus dem beobachteten Ist-Verlauf, getrennte Legacy-Abweichungsperioden und unbekannte Zeiträume; kein Doppeltzählen über Quellen.
- V1/V2 enthalten keine Endgeräteverbindungen; fehlende historische Stichproben/Aktionen können nicht rekonstruiert werden. Bestehende geschützte 256-Perioden-/96-KiB-Grenzen und 30-Tage-Retention unverändert. Vollständige historische Abdeckung/Skalierung bleibt #66 offen. Kein neuer Validierungsvertrag/Cache-Invalidierung. Native Abnahme offen.

# v0.9.2 – FMHC-80 Historiencache-Regression

- V1/V2: stabile explizite Validierungsvertragsrevision statt Produktversion/Commit; exakt qualifizierte Altmanifest-Revisionen von 0.8.2, 0.8.3, 0.9.0 CP1/CP2 und 0.9.1 akzeptiert und bei erfolgreicher Validierung atomar als aktueller Vertrag gespeichert. Keine allgemeine Versionsfreigabe.
- HMAC, vollständiger SHA-256 der komprimierten Datei, Schema-/Payloadprüfung für neue Datensätze, bestehende Retention und Schreibgrenzen unverändert. Unbekannte Vertragsrevisionen oder ungültige Manifeste erzwingen Vollprüfung; manipulierte Rohdateien bleiben blockiert.
- Separater Cache-Ladegrund bleibt auch nach dem Speichern sichtbar (Diagnose und Startup-Log). Upgrade-, Fremdvertrags- und Manipulationsregression für beide Schemata. Bei künftig geänderten Validierungs-/Trust-Regeln Vertragsrevision erhöhen und Altfreigaben erneut qualifizieren.
- Native Abnahme offen; kein Main-Merge/Release.

# v0.9.1 – FMHC-80 CP2.1 / CP3 (Patch-Testkandidat)

- Optionale primäre Peer-Abfragen und Listenphase mit bis zu zwei unterschiedlichen Geräte-Workern. DNS/mehrdeutige Ziele sequenziell, Trust-Vorbereitung serialisiert; gemeinsame 8 s, 48 Ops, 16 Queries und fünf Listen unverändert.
- Geschützte kompakte Endgeräte-Beobachtungsperioden (AP, Band, online/offline/unbekannt, damalige Sollvorgaben/-revision, belegte AP-Signalextrema) in separatem rückwärtskompatiblem Sidecar; keine neue Geräteabfrage, keine Rekonstruktion fehlender Altdaten. Begrenzt auf 256 Zustandsperioden/96 KiB/30 Tage, tatsächlich vorhandene Abdeckung kann geringer sein.
- Explizite Infrastruktur-Topologie- und Messreihenabfragen aus V1/V2, selektive Messwertprojektion, Browser-Auswertung und JSON-Export geladenen Bereichs. Kein automatischer Abruf. Historische Sollabweichungen und Reconnect-Verlauf getrennt innerhalb einer einklappbaren Historie nach technischen Details; beobachtete AP-Signale sind keine Live-Kandidatenmatrix.
- Anzeigeplatzhalter beim erstmaligen Aufbau, Erhalt bereits qualifizierter Namensbindungen bei gleichbleibenden Zielidentitäten und Konfigurationseinstellungen; Reconnect-Dismissal verwendet serverseitige Freigabe und unterdrückt keine ungeklärten Sicherheitswarnungen.
- Native OpenWrt-Abnahme, reale V2-Performance, vollständige historische Infrastruktur-Sollrevisionen/Exporte und Live-AP-Kandidatenqualifikation bleiben offen. Kein Release oder Main-Merge.

# v0.9.0 CP2 – FMHC-80 (nicht-historischer Scope)

- Ein gemeinsamer sequenzieller/optionaler Zwei-Worker-WLAN-Listen-Scheduler mit zentraler Reservierung, Join, Terminal-Cancellation und getrennten Zeit-/Operations-/Fehlerdiagnosen. Primärphase und 8-s-/48-Op-/16-Query-/5-Listen-Grenzen unverändert.
- Servicebeschreibungs-Cache mit isolierten Kopien, Alter/Miss-Diagnose und Terminal-Invalidierung; frische GetInfo-/Messwerte. Peer-Kadenz und Optionen gelten nur für die explizite Monitoring-Sitzung, alte Defaults und geschützte Settings unverändert.
- Peer-Sperre mit erstem Fehler, Auslösestufe, soweit bekannt pseudonymisiertem Gerätebezug und Run-ID über Folgezyklen nachvollziehbar. Kein automatischer Retry oder Aufheben der Sperre.
- Passive Aufnahme über den 300-s-Zyklus regressionsgeprüft; Reconnect unverändert. #76 Live-Aliase während Validierung und konservativer Fallback bleiben bestehen.
- #77D Quellenanalyse: nur beobachtete Assoziation belegbar, keine qualifizierte aktuelle AP-Kandidatenmatrix. Historische Vergleiche und alle weiteren Historienfunktionen CP3; keine neuen Geräteabfragen. Native OpenWrt-A/B-Nachweise weiterhin offen.

# v0.9.0 CP1 – FMHC-80 (Entwicklungsstand)
- Passive Aufnahme über aktuelle Monitoringpause; Reconnect-Grenzen unverändert.
- Live-Infrastruktur-Aliase während Historienvalidierung, ohne Editfreigabe.
- Opt-in WLAN-Listenparallelisierung (2 Geräte), Servicebeschreibungscache und Peer-Kadenz pro Sitzung; Standard unverändert.
- Explizite paginierte historische Rohmesswerte, Browser-Worker-Statistik und JSON-Export; begrenzte Watch-Abweichungen und Reconnect-Audit lesend.
- Native Performance-/Funktionsabnahme, vollständige historische AP-/Band-/Soll-Evidenz, AP-Kandidaten-Research und weitere Qualifizierung aus #80 offen.

# Changelog

## 0.8.3 – FMHC-74 CP1

- Diagnosehistorie sequenziell in Vierergruppen mit begrenzten Einzelwiederholungen, Zeitmessung und konkreten Fehlgründen lesen.
- Aktuelle Beobachtungen nach Profiländerungen und Neuaufnahme direkt auswerten. Verbindungsstatus unabhängig von der Aktionsfreigabe darstellen.
- Gemeinsamer Validierungsfortschritt mit geschätzter Restdauer bei ausreichender Datenlage und ausblendbarem Abschluss. Zeitraumauswertung weiterhin bei gestopptem Monitoring.
- Gemeinsames SVG für Anmeldung, Navigation und Favicon. Dynamische Kartenhöhe und responsive Werkzeugleiste.


## 0.8.2 – FMHC-74 Cache-Checkpoint-Patch (native Qualifikation offen)

- V1/V2-Validierungsindex bei Änderungen nach spätestens dem ersten erfolgreich gespeicherten Zyklus ab zehn Minuten seit dem letzten Sicherungsversuch atomar auf USB aktualisieren. Kein unnötiges Schreiben im Leerlauf; Fehler bleiben sichtbar und werden begrenzt erneut versucht, sauberer Shutdown sichert weiterhin sofort.
- Qualifizierten 0.8.1-CP1-Cache bei unverändertem Validierungsvertrag weiterverwenden; HMAC und vollständiger Dateihash bleiben zwingend. Alle übrigen unbekannten Revisionen werden vollständig validiert. Status und Diagnose-ZIP zeigen Zeitpunkt, Intervall und ungesicherten Cache-Zustand.

## 0.8.1 – FMHC-74 Performance-Patch (native Qualifikation offen)

- Authentifizierter V1/V2-Validierungsindex auf dem USB-Datenträger, mit separatem, aus dem geschützten OpenWrt-Schlüssel abgeleitetem HMAC-Schlüssel. Jede Datei weiterhin vollständig lesen und SHA-256 prüfen; unbekannte/ungültige Cache-Evidenz führt zur Vollprüfung. Bei authentifiziertem Hash-Konflikt sperren, keine Daten löschen. Cache atomar nach erfolgreicher Prüfung und sauberem Shutdown, versions-/buildgebunden.
- Begrenztes typisiertes V1-Health-Fenster; erneut verifizierte unveränderte Dateien können dekodierte Daten wiederverwenden. Keine JSON-Export/Import-Rundreise im Monitoring. Dashboard zeigt V1/V2-Prüffortschritt und Treffer; Logs enthalten Treffer und Vollprüfungen.
- Erststart/Cache-Aufbau und Archiv-/Retention-Prüfungen bleiben vollständig; native OpenWrt-Performance noch nicht nachgewiesen.

## 0.8.0 – FMHC-74 (Entwicklung, Qualifikation offen)

- HTTP/Login und Live-Monitoring vor Abschluss der Historienvalidierung; neue V1/V2-Messungen atomar in denselben Stores, begrenzte Kapazität, keine historischen Auswertungen oder Retention vor Integritätsnachweis. Expliziter Fortschritt und getrennte Zeitmessung, redundanter JSON-Schemadurchlauf vermieden. Bei crash-pending oder ausgeschöpfter Kapazität sichere Wartephase; natives Performanceziel noch offen (#60).
- Endgerätekacheln unterscheiden qualifiziert verbunden, explizit getrennt und nicht belegte Zuordnung. Kein neuer Geräteabruf und keine Statusfreigabe für Reconnect (#72; native Abnahme offen).
- Passive Monitoring-Qualifikation für eindeutig belegten regulären AP mit explizit zugehörigem AP_MLD-MAC-Duplikat; lesende Aktions- und Reconnect-Sperren bleiben bestehen (#71; native Evidenz offen).
- Fachliche Issues werden im gemeinsamen Working Issue bei unveränderten Qualitäts-, PR- und Abnahmegates gebündelt (#73).

## 0.7.0 – FMHC-70 (Entwicklung, Qualifikation offen)

- Diagnose-ZIP aus vorhandenen Backend- und UI-Daten: originale Gerätenamen, Netzwerkidentitäten, beobachtete Adressen, Assoziationsprüfungen, Monitoring-Aufnahmegründe und Reconnect-Evidenz. Authentifizierungsgeheimnisse und Rohpayloads ausgeschlossen; keine zusätzlichen Geräteabfragen.
- Beobachtete IPv4 separat sichtbar, Aufnahmegründe im UI, Last-observed-AP-Cache (max. 512, prozesslokal) und exakte noch gespeicherte Historien-Eingaben nach Run-ID; fehlende Quellen werden ausdrücklich gekennzeichnet.

## 0.6.1 – FMHC-68 (CI-Bugfix)

- Linux-PTY-Regressionstest prüft das persistierte Auth-JSON strukturiert, die Base64-Felder und PBKDF2-SHA256-Verifier unabhängig für neues und vorheriges Passwort. Zufällige Teilstring-Kollisionen mit kurzen Passwörtern erzeugen keinen Fehlalarm mehr; deterministischer synthetischer Regressionsvektor und negative Format-/Verifier-Fälle ergänzt. Terminal-Echo-Kontrolle unverändert; keine Änderung produktiver Authentifizierung, Datenformate oder Geräteoperationen.

## 0.6.0 – FMHC-11 CP4 (Entwicklung, native OpenWrt-Abnahme offen)

- CP3 native Findings: fehlendes BusyBox-stat, leere Rückgaben konnten den Dienststart fälschlich freigeben, procd musste bei einem Stop SIGKILL verwenden. CP4 entfernt stat aus dem Launcher und prüft Mount, Blockgerät, Release, tatsächlich laufendes Binary, INI und Daten-FD nativ vor Produktdatenzugriffen; UUID-Prüfung prüft auch den Rückgabestatus von block. Schreibgeschütztes oder unpassendes Dateisystem blockiert. Read-only Service-Preflight und expliziter Upgrade-Pfad für deaktivierten Dienst mit Sicherung der Dienstdateien ergänzt.
- SIGTERM-Kontext ab Server-Einstieg, abbrechbare History-/Archivvalidierung und Dashboard-Export, Worker-Cancellation vor Mutex, kontrolliertes Warten auf HTTP und Worker vor Store-Schließung. Abgebrochene Prozess-Akquisition startet keine neue History-Paarung; begonnene Schreibpfade werden nicht durch einen ignorierten internen Timeout verlassen. V1/V2 vor Dashboard-Refresh. Diagnosestufen Startup/Shutdown. 30-s-procd-Timeout unverändert; tatsächliche CP3-SIGKILL-Ursache und native CP4-Zeit bleiben zu verifizieren.

## 0.6.0 – FMHC-11 CP3 (Entwicklung, native Dienstabnahme offen)

- OpenWrt: optionaler procd-Dienst mit UUID-/ext4-/RW-Prüfung, begrenztem Warten und Respawn, unverändertem USB-Datenpfad und internem Credential-Key. Dienstmodus hält ein offenes Verzeichnis-Handle; bei Mountwechsel/Read-only stoppt der Prozess, kein Pfad-Fallback auf Flash. Monitoring-Autostart aus #55 unverändert. Kein Eingriff in Netzwerk, Firewall oder Mount-Konfiguration.
- Regression der CP1-Passwort-Mindestlänge auf Owner-Freigabe zurückgenommen: nur nicht leer und gültiges UTF-8. CLI/API/UI synchronisiert; PBKDF2, bestehende Verifier, Login-Sperren und CSRF unverändert.

## 0.6.0 – FMHC-11 CP2 (Entwicklung, native CP2-Abnahme offen)

- CP2: explizite Linux-OpenWrt-Credential-Aktivierung über `--openwrt-credentials` mit privatem Verzeichnis `/etc/fmhc`, zufälligem 256-Bit-Schlüssel, AES-GCM mit zufälligem Nonce und authentifiziertem Dateinamen. Separates Daten-Dateisystem erforderlich; fehlende/falsche Schlüssel bei vorhandenen Chiffraten, falsche Rechte und manipulierte Dateien sperren den Start. Kein Klartext-Fallback; Windows DPAPI und HTTP unverändert. Native synthetische Credential-Smoke-Prüfung ergänzt.

## 0.6.0 – FMHC-11 CP1 (Entwicklung, native OpenWrt-Smoke-Abnahme PASS)

- Einheitlich PBKDF2-SHA256 mit 20.000 Iterationen für neue Admin-Verifier (Version 2); bestehende Version 1 mit 600.000 Iterationen unverändert lesbar. Mindestlänge neuer Passwörter 15 Unicode-Zeichen, keine stillschweigende Migration. HTTP-LAN-Schutz, Sitzungen, CSRF, Sperren bleiben erhalten.
- Privater Linux/mips-softfloat-Testbuild; Linux-Gerätezugangsdaten in CP1 nicht produktiv freigegeben; native CP1-Smoke-Abnahme PASS (2,59 s).

## Repository-Nutzungsentscheidung (21.12.2026, kein Produktversionssprung)

- Öffentliche Repository-Einsicht genehmigt, keine Open-Source-Lizenz oder öffentliche Binär-Release-Freigabe. `LICENSE` ersetzt die bisherige private Nutzungserklärung; ZIP-Vertrag und Prüfungen synchronisiert. Die technische Release-Sperre für öffentliche Repositories bleibt bestehen.

## 0.5.1 – FMHC-55 (Entwicklung, nicht veröffentlicht)

- CP6: 30 Sekunden Sicherheitsabstand je stabiler Mesh-Endgeräteidentität ab dauerhafter Reservierung; andere Endgeräte bleiben bei freiem Ausführungspfad verfügbar. Unverändertes Fünf-Minuten-Fenster für spätere Rückkehrnachweise. Monitoring startet beim Prozessstart mit gespeicherten Einstellungen und bestehenden Startprüfungen, unabhängig von Browser/Anmeldung; manuelles Stoppen/Starten bleibt möglich. Fehlende Voraussetzungen blockieren den Autostart mit Statusgrund; kein automatischer Wiederholungsversuch. Native Abnahme ausstehend.

- CP5: historische ungeklärte oder unterbrochene Reconnect-Reservierungen sperren nicht länger dauerhaft das Mesh. Der bisherige globale Fünf-Minuten-Abstand ab Reservierung gilt unabhängig vom Ergebnis; lesende Diagnose ist währenddessen bei ansonsten qualifiziertem Ziel möglich. Persistente Audit-Evidenz, frische Vorprüfung, Einmal-Reservierung sowie exklusive Ausführung bleiben erhalten; keine automatische Wiederholung und keine Migration/Umdeutung historischer Ergebnisse. Native Abnahme ausstehend.

- CP4: Reconnect-Rückkehr anhand frischer, eindeutiger Mesh-Identität unabhängig von AP, Band und vorheriger WLAN-Stations-UID; Ausführungswirkung, Konfigurationsschutz und Soll getrennt. Bis fünf Minuten nach Abschluss kann ein frischer Monitoring-Zyklus dieselbe reservierte Aktion vervollständigen; ursprünglicher Versuch bleibt im Audit unverändert. Kein weiterer Trennversuch. Native Abnahme ausstehend.

- CP3: historische IPv4-Mehrfachbelegung nur bei explizit inaktivem Fremd-Host, gültiger fremder Identität und vollständig bestätigten inaktiven Stationsreferenzen als Historie behandeln; aktive, unbekannte oder widersprüchliche Identität bleibt blockiert.

- CP2: Reconnect ohne vollständige TR-064-Assoziationszählung; frische lokale Stationsliste und Einzelstationsnachweis bleiben verpflichtend. Bei direktem Master entfällt ein redundanter vollständiger Vorprüfungsdurchlauf. Keine Abhängigkeit von Watch-/Ping-Eignung; fehlende Client-IPv4 allein blockiert nicht, widersprüchliche Adressdaten weiterhin. Konfigurationsschutz, Remote-AP-Korrelation, Einmal-Reservierung, DELETE und Nachprüfung bleiben erhalten. Diagnoseexport enthält Geräteinformationen. Native Qualifikation ausstehend.

- WLAN-Reconnect: starre Modell- und Firmware-Allowlist in Geräteübersicht und Vorprüfung entfernt. Authentifizierter DeviceInfo-Abgleich, AP-/Stationsidentität und alle übrigen Ausführungsprüfungen bleiben verpflichtend; Firmware nur Diagnoseinformation. Keine neue Modell-/Versionsfreigabeliste oder Änderung des Disconnect-Verfahrens. Neue Diagnose unterscheidet Geräteinformation/Identität von Transportfehlern. Reale Modell-/Firmwarekompatibilität und Owner-Abnahme ausstehend.

## 0.5.0 – in Entwicklung (FMHC-53)

- CP6: Browser-Origin-Kompatibilität für HTTP-POSTs, begrenzte Origin-/Fetch-Site-Diagnosekategorien, Passwortpolicy nur nicht leer (gültiges UTF-8); keine passwortspezifische Längen-/Zeichenklassenbegrenzung. Native iPhone-Wiederholungsprüfung ausstehend.
- CP5: konsolidierter HTTP-MVS ersetzt die nachfolgenden historischen HTTPS-Checkpoints. Offline-Ersteinrichtung und Passwort-Reset (Parameter oder verdeckt interaktiv), neuer separater PBKDF2-Verifier ohne Passwortmigration, Passwort-only-Anmeldung und Abmeldung, serverseitige RAM-Sitzungen, individuelle CSRF-Tokens, Passwortrotation ohne Monitoring-Neustart, gestaffelte IP-Sperre und begrenzte API-Sicherheitsdiagnose. Keine automatische Firewall-/Gerätemutation; bestehende Mesh-Daten bleiben bestehen. Native Abnahme ausstehend.

Historische Entwicklungsstände (durch CP5 ersetzt, nicht aktiver Zugriffspfad):

- CP4: eigenes FMHC-Administratorpasswort im HTTPS-LAN-Modus mit aktuellem Passwort und Bestätigung ändern; Initialhinweis, sichere v1→v2-Verifier-Migration mit Salt/PBKDF2 und sofortige Neuanmeldung, bestehende CA und Monitoring unberührt. Keine Klartextspeicherung und kein Downgrade auf ältere LAN-Builds. Native Abnahme ausstehend.

- CP3: Browser-API-Aufrufe nutzen die vorhandene same-origin HTTP-Authentifizierung auch nach der HTTPS-Admin-Anmeldung. Initialisierungsfehler ersetzen die sichtbare Ladeanzeige; TLS-, Passwort-, Host-/Origin- und Sitzungsprüfungen bleiben unverändert. Regressionstests für Transport und tatsächlichen Chromium-Start in beiden Servermodi.

- CP2: sichere Standard-INI beim Erststart, fester IPv4-Port, expliziter LAN-Modus mit offline initialisiertem separatem Admin-Passwort, eigener HTTPS-CA und IP-gebundenen Leaf-Zertifikaten, zusätzliche Socket-/Subnetz-/Origin-Prüfungen; vorhandene Token- und Recovery-Grenzen bleiben bestehen. Keine automatische Firewall-Änderung. Webserver-Diagnose und kopierbare URLs in Einstellungen; native Abnahme ausstehend.

- CP1: Plattformneutraler, strikter Parser für `fmhc.ini` neben dem tatsächlichen Programm, mit genau zwei Servereinstellungen, expliziter IPv4-Bindungsabbildung und Tests für gültige/ungültige Konfigurationen. Noch nicht mit dem laufenden Webserver verbunden; kein LAN-Zugriff, keine Änderung der bisherigen Loopback-Sicherheitsgrenzen. Weitere Sicherheits- und Startentscheidungen sowie vollständige Qualifikation ausstehend.

## 0.4.0 – in Entwicklung (FMHC-50)

- CP6: AP-Sollauswahl aus qualifizierter Erkennung und Monitoring nach vollständiger ID dedupliziert; historische Ersatzoption erst nach Abgleich beider Quellen, Entwurf unverändert. AP-Ausschnitt mit eigenem Endgerätefilter (überwachte / alle direkt verbundenen / keine), eigenem Auto-/5-%-Zoom, vertikal zentrierten Vorfahren und ohne begrenzten vertikalen Karten-Scrollbereich. Mesh-Übersicht und Bewertungs-/Speicherlogik unverändert.

- CP5: Mesh-Schema 9.6 (FRITZ!OS 8.55) vorläufig explizit als `observed_subset` freigegeben, damit Live-Telemetrie wieder verarbeitet werden kann. Bestehende Parser-, Identitäts- und Sicherheitsprüfungen bleiben unverändert; andere unbekannte Versionen bleiben gesperrt. Vollständige semantische Kompatibilitätsprüfung und aussagekräftige Fehleranzeige bei nicht unterstützten Versionen in #51.

- CP4: interne Navigation über vollständige Gerätekacheln und Verbindungselemente, horizontaler AP-Ausschnitt mit direktem Uplink und direkt verbundenen (auch nicht überwachten) Endgeräten, Mesh Master führt zur Übersicht. Separate Aufklapp- und Stift-Aktionen; vorhandene Sollwert- und Endgeräteprofil-Dialoge samt AP-Präferenz werden wiederverwendet. Keine Änderung der Persistenz oder Bewertungsregeln. Native Neuabnahme ausstehend.

- Kontextbezogene Dashboard-Ansichten für APs, Endgeräte und Verbindungen statt unten angehängtem Drill-down. Gemeinsame Monitoring-Aktionsleiste und Abrufstatus, direkte Rückkehr zur Mesh-Übersicht, pseudonymisierte Hash-Routen und Browser-Historie. Gerätedetail folgt der Geräteidentität, Verbindungsdetail bleibt an der gewählten Zuordnung. Kein neuer Geräteabruf, keine Änderung der Sicherheits- oder Bewertungslogik. Native Abnahme ausstehend.

## 0.3.0 – in Entwicklung (FMHC-46)

- CP3: kompakte Netzwerkgeräteübersicht mit Icon-Aktionen und Tooltips, Such-/Filterleiste, Trefferzahl und ausklappbaren Verbindungsdetails. Monitoring-Aufnahme bleibt über reguläre Abrufzyklen hinweg bearbeitbar; Speicherung prüft den aktuellen Snapshot derselben Sitzung und die eindeutige Identität/AP-Vorgabe. Manuelle Erkennung und Reconnect-Sicherheitsgates unverändert.

- Lokale Netzwerkgeräteliste unter der Mesh-Topologie, aus regulärem Master-Snapshot statt zusätzlicher Abfrage. Infrastruktur getrennt, Endgeräte nach Identität gruppiert; Monitoring-Aufnahme/-Entfernung und gemeinsamer Reconnect-Dialog.
- Reconnect-Kandidaten unabhängig von dauerhafter Watchlist, weiterhin mit aktiver Sitzung, genau einer exklusiven Operation und bestehender Sicherheitsvorprüfung. Technische und native Qualifikation ausstehend.

## 0.2.0 – FMHC-44 WLAN-Reconnect und Netzwerkgeräteliste (Entwicklung, nicht veröffentlicht)

- CP1b: Reconnect-Vorprüfung verwendet vorhandene automatische HTTPS-Pin-Richtlinie nur für zuvor gepinnte, gespeicherte Ziele im exklusiven Job; AP-Hook erst nach frischem Identitätsnachweis. Bei tatsächlicher Rotation neuer Pin geschützt gespeichert, alte Bestätigung verworfen und unmittelbarer Folgezyklus mit neuer Revision; kein Trennversuch auf geänderter Trust-Basis, keine neuen Firmware- oder AP-Freigaben. Native Geräteprüfung offen.

- Header: tatsächliche Build-Version aus bestehender Sitzungs-API neben dem Anwendungstitel; keine zusätzliche Abfrage oder hartcodierte Versionsnummer. Kompakte responsive Darstellung, Entwicklungsbuild explizit und nicht belegte Versionsangaben ausgeblendet.

- CP1: Fehler beim Abruf der AP-Gerätebeschreibung werden getrennt von der Firmware-Qualifikation gemeldet; TLS-Pin-Abweichungen und Zeitlimits bleiben echte Sperrgründe, unbekannte Fehler werden sicher abstrahiert. Keine Firmwareprüfung ohne erfolgreich gelesene Gerätebeschreibung; tatsächliche Firmware-Qualifikation und sämtliche übrigen Dispatch-Gates bleiben unverändert. Regressionstest für drei Fehlerfälle sowie Firmware-Pass-/Fail-Pfad; native Trust-Ursache und vollständige WLAN-Client-Abdeckung noch offen.

## FMHC-42 – Horizontale Mesh-Topologie (Entwicklung)

- CP15-UX-Nacharbeit: gemeinsame kompakte Gerätefarben-/Kennzahllegende oberhalb der Mesh-Topologie, einheitliche Statusbegriffe und getrennte neutrale Zustände. Routine-Abruftext in vorhandene Verbindungsdetails verschoben; historische/pausierte Status bleiben sichtbar. Keine Änderung der Soll-/Health-Bewertung, Abrufzeiten oder Reconnect-Logik. Native Neuabnahme offen.

- CP13-UX-Nacharbeit: einzige Überschrift Mesh-Übersicht, ruhige Minutenstufen für Datenalter, sekundengenauer serverbasierter Countdown mit Wartefortschritt, bündige Zeitspalten. Bestätigte Erfolgs-/erledigte Meldungen nach fünf Sekunden ausblenden; Warnungen/Fehler nicht zeitgesteuert entfernen. Keine Routinebanner für geladene Einrichtung oder erfolgreich aktualisierte Topologie. UI-only.

- CP11-UX-Nacharbeit: alternierender Monitoring-Start-/Stopp-Button in Kartenaktionsleiste, Einmalabruf nur noch als Diagnose im Mesh-Management, detaillierter Monitoringstatus in Einstellungen. Lokale, snapshotbezogene Datenaltersanzeige und serverbasierter Countdown rechts neben der Legende; kein zusätzlicher Geräteabruf. Statischer Beobachtungsmodus entfernt, gezeichnetes SVG-Chevron. Bewertungs- und Sicherheitsverträge unverändert.

- Native CP9-Korrektur: Begrenzung des Historienfensters blockiert nicht länger die PHY-Summe des eindeutig zugeordneten letzten Snapshot-Frames. Keine zeitliche Aggregation oder Rückfüllung; übrige Evidenz-Gates unverändert. Kompakte Summe erst nach Addition auf ganze Mbit/s gerundet, Banddetails und Export exakt. Native Neuabnahme offen.

- Native CP7-Nacharbeit: gerichtete PHY-Bruttoraten ausschließlich links nach rechts in der Karte; kompakte Summe nur bei bereits qualifizierter disjunkter Evidenz, Bandwerte nach Klick. Rückrichtung bleibt in Detailansicht/Export erhalten. Aufgeräumte Aktionsleiste, 0/1-Schalter, keine redundanten Kopfstatistiken. Rechte Spalte unverändert.

- Native CP4-Nacharbeit: kompakte Standardzeilen je Verbindung/Instanz, anklickbare Detailerweiterung mit unverändertem Drilldown; nicht zugeordnete überwachte Endgeräte separat ganz rechts, ohne erfundene Anschlusslinien. Native Neuabnahme offen.

- Orthogonale Links-nach-rechts-Netzkarte, getrennte Linkinstanzen und PHY-Richtungen, Peer-Kanalbreite je Abfrageseite sowie unabhängige Statuskennzeichnung der bestehenden Sollkriterien. Nicht qualifizierte und historische Daten bleiben neutral; unbekannte Parent-Pfade und zusätzliche beobachtete Links separat, ohne erfundene Hierarchie. Lesbarer Auto-Zoom und Scrollen bei großen Topologien. Keine Änderungen an Messquellen, Bewertungslogik, Geräteaktionen oder Persistenz. Native UX-Abnahme offen.

## FMHC-24 – Dashboard-Geräteverwaltung (Entwicklung)

- Native CP6-Korrekturen: Aufnahme/Entfernung und explizite frische, alphabetisch sortierte Endgeräteerkennung während aktiver Session an sicherer Grenze. Gemeinsame, atomare Infrastruktur-Sollwertspeicherung und stabile Modal-Controls über Status-/Snapshotwechsel; konsistente Save-/Abbruch-/ESC-/X-Semantik, verständliche Watch-Felder und bestehende gerichtete Istbeobachtungen. Keine neuen Quellen, Vorlagen oder Geräte-Schreibaktionen. Technische und native Neuqualifikation erforderlich.

- Direkte Aufnahme und Entfernung expliziter Endgeräte-Opt-ins im Dashboard; vorhandene geschützte Profilverwaltung bleibt gemeinsam. Aufnahme/Entfernung nur bei gestopptem Monitoring. Sollregeln vorhandener Profile und exakter WLAN-Linkinstanzen an der sicheren Wartegrenze ohne Stop/Restart speichern. Unveränderte Regelrevisionen und Abweichungsperioden bleiben erhalten, geänderte Regeln benötigen neue qualifizierte Evidenz. Kein Reconnect, keine Geräteänderung und keine neue Quellenfreigabe. Native Abnahme offen.

## FMHC-29 – DATA-07 MLD-Uplinks (Entwicklung)

- Q7-only MLD-Forschungsblock: per-Link-Snapshot-Multiplizität, Affiliation/Link-ID-Form, pseudonymisierte Schnittstellen, Rollen, Stations-Link-ID-Gleichheitsbeobachtung, getrennte lokale und reziproke Kanalbreiten mit Zeitgrenzen. Keine Ableitung gemeinsamer Breite, keine zusätzliche IO, keine Quellenpromotion, keine Änderung der vier Sollkriterien oder PHY-Richtungen. Native Gegenprobe offen.

## FMHC-28 – DATA-07 reguläre Uplinks (Entwicklung)

- Separater Q7-Forschungsblock für reguläre Uplink-Seiten: exakte pseudonymisierte lokale und Peer-Schnittstelle aus dem Mesh-Snapshot, gemeldete Rolle/is_upstream, abgeleitete Parent-Zuordnung, Kanal und Radio-Kontext getrennt von Stations- und reziproker Referenzbreite. Lokale Abrufreihenfolge und Zeitdifferenz, fehlende/mehrdeutige Daten, Konflikte, MLD-Ausschluss und Service-4-Inventar explizit. Keine unabhängige lokale Bindung aus fehlender BSSID, keine Hersteller-Freshness-Behauptung, keine Übernahme der Gegenseite, keine zusätzliche IO oder Quellenpromotion. Native wiederholte Gegenproben offen.

## FMHC-27 – Q7.3 (Entwicklung)

- Manuelle Q7-Quellendiagnose nutzt die bereits ausdrücklich aktivierte automatische Trust-Policy für zuvor gepinnte, gespeicherte HTTPS-Ziele. Zusätzliche Peer-Beobachtungen ausschließlich für im aktuellen Master-Snapshot eindeutig qualifizierte private IPv4-Literalziele, vor der Verbindung; manuelle Policy und ungepinnte/mehrdeutige Ziele unverändert fail-closed. Credential-freie Beobachtung, geschützte revisions-/run-/zielgebundene Persistenz vor exakt gepinntem Transport, keine Wiederholung bei erneutem Pin-/Auth-Fehler. Q7 publiziert nur vorhandene lokale Trust-Statusänderungen; keine Geräteänderung, Collector-/History-/Health-/Recovery-Promotion oder neue Zeitbudgets. Native Q7.3-Abnahme offen.

## FMHC-17 – DATA-07 Q7.2 (Entwicklung)

- Manueller Q7-Quellenexport: sichere TR-064-Ausschlussgründe je Link-Seite, getrennte gemeldete Uplink-/Downlink-/MLD-Kontexte, exakte BSSID-/Kanal-Korrelation der bereits ausgeführten GetInfo-Aufrufe und lokale Abrufzeit. Kandidaten bleiben diagnostisch; keine zusätzlichen Geräteabfragen, Trust-, Collector-, History- oder Bewertungsfreigabe. Native Quellenqualifikation offen.

## FMHC-17 CP7.2 DATA-07 Q6 – Budget, Stufendiagnose und Quellenqualifikation

- Eindeutige, stabil gebundene Mesh-Elternkette: 700 ms für direkte/unbekannte Pfade, 1500 ms bei mindestens zwei WLAN-Hops. Kein Modellsonderfall und keine Änderung der globalen 8 s/48 Operationen/16 Peer-Queries. Primärabfragen zuerst, 150 ms Restreserve. Sitzungsgebundene Planung anhand ältester tatsächlicher Versuche und erfolgreicher Listen; positive Referenzen erhalten eine Gelegenheit, ohne Messwerte über Zyklen zu übernehmen.
- Transiente Q6-Diagnose mit Topologie-Hops, Restbudget, SOAP-/Download-/Parse-/Gesamtdauer, Antwortgröße und Timeoutphase. Präzise Skip-Gründe nach optionalem Timeout bzw. terminalem Fehler. Keine neuen Zugriffspfade, keine Rohdaten.
- Pro Linkseite explizite Quellenentscheidung: Referenzübereinstimmung, Konflikt, fehlender Kandidat, unbewiesene Link- oder MLD-Identität. Herstellervertrag WLANConfiguration §2.23/2.38: geräteweite AP-Liste und anfragender Client statt beliebiger Uplink; keine neue Messwertfreigabe ohne unabhängigen Nachweis. C/D bleiben hinsichtlich bilateraler Messwertfreigabe offen. History, Metrik-IDs, CP12 und Trust-Gates unverändert.

## FMHC-17 CP7.2 DATA-07 Q5 – Aktive Qualifikation der WLAN-Geräteliste

- Neue dedizierte, lesende TR-064-Gerätelistenprüfung nach allen bestehenden Peer-Abfragen, nur bei Peer-Opt-in und auf bereits gebundenen HTTPS-Geräten. Fester Action-Vertrag, origin- und pfadgebundener Listenabruf ohne Authentifizierungsretry, maximal fünf Geräte, zwei logische Operationen je Liste, 700 ms je Probe und 150 ms Restreserve innerhalb der unveränderten Gesamtbudgets (8 s, 48 Operationen, 16 bestehende Peer-Abfragen). Fehler/Skip explizit, Auth-/Trust-Fehler stoppen weitere optionale Reads.
- Geräteweite Liste (Herstellervertrag §2.23): begrenzte XML-Auswertung, Zähl-/Feld-/Mehrdeutigkeitsprüfung, nur pseudonymisierte Linkseiten-Kandidaten nach MAC/Kanal, bestehende MLD-Alias-Kandidaten ausschließlich diagnostisch. Keine Rohlisten, Adressen, SID, fremden Clientdetails, Band-/BSSID-Inferenz oder neue Messwertfreigabe. Kandidatenbreite und Vergleich zur vorhandenen Messung im optionalen transienten Audit `wlan_list_probes`; History, Sollwerte, CP12 und bestehende Peer-Gates unverändert. By-IP/Index und Caller-MLO bleiben ohne neue Aufrufe; unabhängige MLD-/bilaterale Qualifikation offen. Native Q5-Evidenz erforderlich.

## FMHC-17 CP7.2 DATA-07 Q4 – Alternative Quellen und expliziter MLD-Kontext

- Die bereits gelesenen SCPD-Beschreibungen werden zusätzlich auf feste Argumentverträge der Assoziationszählung, der Index-/IP-basierten Assoziationsabfrage, des WLAN-Gerätelistenpfads und der anfragenden Client-Verbindung (einschließlich MLO-Liste) untersucht. Nur kategoriale Ergebnisse, keine Ausführung der alternativen Actions. Advertisiert bzw. strukturell passend bedeutet nicht als Repeater-Uplink-Quelle qualifiziert.
- Für bestehende gesperrte MLD-Alias-Kandidaten getrennte begrenzte Zähler zur expliziten MLD-MAC-Zugehörigkeit, Link-ID-Form (0–15, keine Eindeutigkeitsbehauptung) und Zahl ungebundener Aggregate. Gleicher Snapshot, kein unabhängiger Hardwarebeleg; keine Rohadresse oder rohe Link-ID. Remote-MAC-Sperren, Q3-Abfrageoptimierung/Budgets, vier Sollprüfungen, CP12, Metrik-IDs und History-Schemata unverändert. Bereinigter Dashboard-Export validiert die additiven optionalen Felder. Neue Messquelle und native Q4-Qualifikation offen. Herstellerverträge: [WLANConfiguration §§2.19–2.23, 2.38](https://fritz.support/resources/TR-064_WLAN_Configuration.pdf), [Mesh-JSON v8.7](https://fritz.support/resources/Mesh-Topology_Schema_v8.7.json).

## FMHC-17 CP7.2 DATA-07 Q3 – Collector-Effizienz und Budgetdiagnose auf CP12

- Identische, erfolgreich gelesene SCPD-Beschreibungen werden nur innerhalb desselben gebundenen Gerätescans wiederverwendet; jedes servicebezogene GetInfo und alle bestehenden Prüfungen bleiben frisch. Keine Wiederverwendung fehlgeschlagener Abrufe oder geräte-/zyklusübergreifende Zwischenspeicherung. Unveränderte Zeit-, Operations- und Peer-Abfragelimits.
- Vollständig untersuchte Geräte behalten bei einem späteren globalen Budgetabbruch den belegten Grund einer fehlenden Service-Zuordnung für tatsächlich unmatched Kandidaten. Unvollständige Scans oder noch nicht ausgeführte qualifizierte Abfragen erhalten keine solche Entlastung. Bestehende History-Gründe, vier Sollprüfungen, MLD-/Identitäts-/Trust-Gates und CP12 unverändert. Q3-A/B bleiben ohne neue freigegebene Messquelle; native Q3-Qualifikation offen.

## FMHC-17 CP7.2 DATA-07 Q2 – Zuordnungsdiagnose auf CP12

- Bestehender Peer-Service-Audit um begrenzte kategoriale BSSID-/Kanalzustände, Kandidaten-/Identitätsübereinstimmungen und beobachtete Schnittstellenrollen erweitert. Gerätebezogene Vorfilterzählung unterscheidet Identitäts- und Kanalkontext-Ablehnungen sowie mögliche MLD-Aliasse (Teilmenge der Identitätsablehnungen). Nur bereits eingelesene Daten bei aktiviertem Peer-Opt-in; keine zusätzlichen Anfragen, kein erweitertes Abfrageziel, kein verändertes Budget. Rollen sind Diagnosekontext, kein neuer Gate oder Aliasnachweis. Keine Roh-MAC/BSSID/SSID/IP oder Serviceantwort im Audit, keine History-Schema-Änderung. Vorhandene vier Sollprüfungen und alle CP12-Reconnect-/Historienregeln unverändert. Q2-Nativqualifikation offen.

## FMHC-21 CP12 – Historiengrenze beim Reconnect

- Nach dauerhaft bestätigter Reconnect-Reservierung, vor möglichem Dispatch, werden die bisherigen Abweichungsperioden ausschließlich des gewählten Endgeräts (Master-/Client-/Target-Identität) am letzten tatsächlich beobachteten Zeitpunkt abgeschlossen. Der nächste qualifizierte Monitoringabruf beginnt eine neue Periode mit Untergrenze, auch innerhalb des normalen Messlückenfensters und bei unveränderter Sollabweichung. Lesende Diagnose und vor Reservierung abgebrochene Prüfung bleiben ohne diese explizite Historienunterbrechung. Andere Endgeräte bleiben unverändert. Speicher-/Readback-Fehler sperren die Dauerprojektion, ohne Reconnect-Audit, Cooldown oder Dispatch-Regeln zu ändern. Keine neuen Abfragen oder Dateiformate. Native Historienabnahme offen.

## FMHC-21 CP11 – Reconnect-Meldungen dauerhaft ausblenden

- X entfernt die gesamte abgeschlossene, sichere Ergebniskarte. Pro Vorgangs-ID separat geschützte lokale Anzeigepräferenz, unabhängig von wechselndem Loopback-Port und Browser. Neuer Vorgang wieder sichtbar. Aktive, reservierte oder ungeklärte Ergebnisse nicht ausblendbar. Keine Änderung des Aktionsprotokolls, der Sperren, des Cooldowns oder der Dashboard-Evidenz; bei Speicherfehler bleibt die Karte sichtbar. Historischer Gesamtverlauf separat geplant. Native UX-Abnahme offen.

## FMHC-21 CP10 – kompakte Reconnect-Ergebnisanzeige

- Erfolgreiche Reconnects und lesende Diagnosen nach 60 Sekunden kompakt; Live-Abschluss startet den UI-Countdown, bereits ältere gespeicherte Ergebnisse sind sofort kompakt. Vorprüfungsfehler manuell einklappbar; Details und Diagnoseexport wieder aufrufbar. Aktive und ungeklärte/reservierte Vorgänge dauerhaft vollständig sichtbar. Manuelle Auswahl gilt für den aktuellen UI-Aufenthalt und bleibt bei Monitoring-Redraw und Navigation erhalten. Erfolgsdetails ohne Fehlerbezeichnung. Keine Änderung an Sicherheitsprotokoll, Cooldown, Sperren, Geräteoperationen oder Backend. Native UX-Abnahme offen.

## FMHC-21 CP9 – eindeutige AP-Multi-MAC-Korrelation

- Parent-Identität verwendet die expliziten Geräte-/Schnittstellen-MACs desselben qualifizierten Mesh-Knotens aus dem authentifizierten Snapshot. Geräteübergreifende MAC-Konflikte und konkurrierende Host-Claims sperren; keine aus IP, Name, Suffix oder Adressarithmetik abgeleiteten MACs. Host-MAC-Liste nur Diagnose/Konfliktbeleg, keine alleinige Freigabe. IP-/Aktiv-/Mesh-UID-/Link-/Topologiepfad-, Trust-, Stations- und Dispatch-Gates bleiben erhalten. Anonymisierte Zähler, keine weiteren Geräteabfragen. Native CP9-Abnahme offen.

## FMHC-21 CP8 – spezifische Parent-Diagnose

- Erste abgelehnte Parent-Bedingung und begrenzte anonymisierte Teilzählungen in AP- und Master-Recheck-Prüfspur. Native CP8-Diagnose identifizierte die fehlende MAC-Übereinstimmung bei passender aktiver IPv4-Adresse; keine WLAN-Trennung.

## FMHC-21 CP7 – Remote-Master LAN/WLAN-UID-Korrelation

- Korrigiert die nativ beobachtete Kardinalitätsblockade nur für Remote-Master-Qualifikation: eine eindeutige aktive UID und ausschließlich unabhängig qualifizierte inaktive Referenzen desselben frischen Stationsabrufs zulässig. Keine unbekannten, fehlenden, doppelten oder fremden Referenzen. Lokale/direkte Ausführung unverändert strikt. Anonymisierte WLAN-UID-Zähler im Diagnoseexport. Native Referenzstruktur und weitere Vorprüfungen bleiben zu bestätigen.

## FMHC-21 CP6 – lesende Reconnect-Diagnose und Prüfspur

- Bisher generische Ablehnungen von Listen-/Host-Korrelationen getrennt diagnostiziert. Begrenzte, anonymisierte Prüfspur mit erfolgreichen und abgelehnten Schritten, HTTP-Status und Stationszählern. Expliziter lesender Diagnosemodus im Reconnect-Dialog bis einschließlich finaler lokaler Vorprüfung; keine Reservierung, keine WLAN-Trennung. Bestehende Sicherheitsbedingungen unverändert. Ältere Prüfspuren können zum Schutz des begrenzten lokalen Speichers entfallen.

## FMHC-21 CP5 – aktive Remote-Station eindeutig auswählen

- Remote-Master-Vorprüfung wertet alle identitätsbezogenen Stationseinträge unabhängig von ihrer Reihenfolge aus. Nur exakt qualifizierte state-0-Einträge werden von der aktiven Auswahl getrennt; genau eine aktive Remote-Station erforderlich. Direkte/lokale Ausführung und alle unabhängigen UID-/LAN-/Parent-/Association-/Trust-/Dispatch-Gates bleiben strikt. Anonymisierte Zähler im Fehlerdialog und Export; native Koexistenz und Wiederverbindung noch nicht nachgewiesen.

## FMHC-21 CP4 – Null-MAC-Platzhalter bei Reconnect

- Korrigiert den nativ nachgewiesenen Stationsqualifikationsfehler: ausschließlich der exakte optionale MLD-Null-MAC-String `00:00:00:00:00:00` wird wie ein fehlender MLD-Wert behandelt. Echte MLD-Adressen, andere ungültige Darstellungen, aktives MLO und alle übrigen Identitäts-/Trust-/Dispatch-Gates bleiben unverändert. RED/GREEN-Regression für lokale und entfernte Stationen; native Reconnect-Abnahme ausstehend.

## FMHC-21 CP3 – Reconnect UX und Diagnostik

- Eigener Bestätigungsdialog mit expliziter Risikoakzeptanz, serverbasierte Status-/Ergebnisanzeige und anonymisierter Diagnoseexport. Detailübersicht mit qualifizierter lokaler IPv4, verbesserter Dauerformatierung. Während Reconnect bleiben die zuletzt belegten Sollfarben anderer Geräte erhalten; keine zusätzliche Messung oder neue Recovery-Berechtigung. Stationsprüfung mit redigierten konkreten Ablehnungsgründen, Vorprüfungsdiagnosen getrennt von Dispatch-Reservierungen geschützt gespeichert.

## FMHC-21 CP1 – Endgeräte-Sollabweichungsdauer

- Eigenständige geschützte lokale Abweichungsperioden für explizit überwachte Endgeräte, ohne zusätzliche Abfragen oder Änderung der Infrastruktur-Historie. Belegte Dauer je Band/AP und aggregiert; Messlücken, neue Sessions und Sollrevisionen trennen Perioden. 30 Tage/128 abgeschlossene Perioden/96 KiB als begrenzter CP1-Speicher; keine Rückdatierung, keine Uhrzeitfortschreibung. Separates lokales Profilfile, nicht Teil des bestehenden V1/V2-History-Backups. Reconnect-Ausführung noch nicht integriert.
- Separater Web-HTTPS-Sessionadapter auf derselben TLS-/Adress-/Pin-Implementierung, fest auf Port 443 des vorhandenen freigegebenen Geräts begrenzt. PBKDF2-v2-Login, begrenzte WLAN-/LAN-Leseaufrufe und Logout; kein Schreibpfad, kein HTTP-Fallback, keine automatische Änderung eines abweichenden Web-Zertifikats.

## FMHC-17 CP7.2 DATA-07 Q1 – WLAN-Service- und Budgetdiagnostik

- Additive, flüchtige Diagnose im Dashboard-Evidenzexport: angebotene WLAN-Service-Version und konkrete Control-Instanz, Prüf-/Zuordnungsstufe, pseudonymisierte Link-Kandidaten, Zeitbudget-Scope und erster Budget-Abbruchgrund. Keine zusätzliche Geräteabfrage, keine Änderung der bisherigen vier Sollkriterien oder History-Schemata. Native Qualifikation offen.

## FMHC-17 CP7.2 – UI-Konsolidierung

- Dashboard auf Monitoring, Topologie, Export und kompakte grafische Objektansichten fokussiert; allgemeine Übersichten und technische Evidenz eingeklappt. Aufnahme und Verwaltung der Endgeräte im Mesh-Management; globale Messparameter und bestehende V2-Aufbewahrung in Einstellungen. Geschützte persistente Monitoring-Einstellungen und Bearbeitung bestehender Opt-ins ohne erneuten Scan im gleichen Zielkontext; neuer AP benötigt belegte Erkennung. Native Abnahme offen.

## FMHC-17 CP7.1 – Endgeräte in der Mesh-Topologie

- Separate sichtbare Endgeräte-Knoten für ausgewählte Profile, belegte AP-Kanten nur bei exakt passender Run-/Master-Zuordnung, Roaming, gerichtete Linkraten, Band-/AP-Sollvergleich, Drill-down und Sichtbarkeitsschalter. Unbekannte Zuordnung ohne Kante; historische Evidenz neutral. Infrastruktur-Zähler, Health, History und Geräteabfragen unverändert. Native Abnahme offen.

## FMHC-17 CP7 – Selektive passive Endgeräteüberwachung und Snapshot-Hotfix

- Manuelle Endgeräteliste, Auswahl und AD01-Ergebnis bleiben beim Monitoring-Start/-Stopp erhalten, solange Profilrevision und Sicherheitskontext unverändert sind. Keine Lockerung der wechselseitigen Startsperren; historische Momentaufnahme bleibt gekennzeichnet.
- Explizites Opt-in pro eindeutig zugeordnetem WLAN-/LAN-Endgerät, geschützt gespeicherte lokale Profile (maximal 64), Nutzungszweck und optionale Band-/AP-Regeln. Default OFF, Deaktivierung entfernt das lokale Profil. Keine automatische Vollinventur.
- Separate passive Client-Projektion aus vorhandenem authentifiziertem Master-Abruf, ausschließlich ausgewählte Identitäten; Sollvergleich von Health getrennt, Datenlücken und Mehrdeutigkeit unbekannt. Keine zusätzlichen Endgeräte-Pings oder AP-Abfragen, keine Client-Historisierung, Recovery oder Infrastruktur-Health-Änderung. Native CP7-Abnahme offen.

## FMHC-17 CP6 – Korrektur der PHY-Verlaufsbewertung

- Ergänzt die gepaarte Medianstatistik um den passiven Vor-/Nachlaufvergleich, erste beobachtete Überschreitung und abschließende Folge erhöhter Abrufwerte je Richtung. Regression: ein dauerhafter Anstieg kann trotz gepaarter Median-Differenz 0 auftreten. Fehlende/unvollständige Evidenz bleibt nicht eindeutig bewertbar. Keine zusätzliche Geräteabfrage, kein geändertes Rohformat oder Health-/Recovery-Eingriff. Native UI-Nachabnahme offen.

## FMHC-17 CP6 – aktiver AD01-Endgerätetest

- Separater begrenzter Testkern, eindeutige private Zielbindung aus frischen Master-Snapshots, native Windows-Echo-Klassifikation, UI mit Fortschritt, Abbruch, getrennten PHY-Richtungen und anonymisiertem Export. Keine passive History-/Health- oder Recovery-Änderung. Native Abnahme offen.

## FMHC-17 CP6 – Vorbereitung der AD01-Zeitqualifikation

- Additive lokale monotone Zeitdiagnostik für bestehende manuelle Endgeräte-Snapshots und ausgewählte TR-064-Abfragen. Keine zusätzlichen Geräteoperationen oder Änderung bestehender Sicherheitsgrenzen; tatsächliche Schnittstellenlatenz und Messfrische vor Umsetzung der aktiven zehn Messpaare noch zu qualifizieren.

## FMHC-17 CP5.3 – Sichtbare Gerätetests und konsistente Endgerätediagnostik

- Geräteaktionen direkt im Mesh-Management; AP-/Band-Gruppierung und frische lokale Namensprojektion. Gemeinsamer, explizit policy-gebundener Trust-Lifecycle mit ausgewählter AP-Vorbereitung; keine neue Vertrauenspolitik. Feinere MLO/MAC-Rollenevidenz ohne Lockerung der ursprünglichen Assoziationsgates; native Qualifikation offen.

## FMHC-17 CP5.2 – gezielte Endgeräte-Diagnose

- Konkrete sichere Stufen-/Fehlercodes für die ausgewählte TR-064-Abfrage und Einzelprüfungen der Assoziation. Unveränderte Lesepfade, Vertrauensgrenzen und Zusatzbudgets. Repeater-Uplink-Nullwerte ausdrücklich als ungeklärte Rohwerte statt qualifizierter Kapazität. Reale Ursache/semantische Qualifikation weiterhin offen; Master-Parität und Repeater-Fehlerpfade durch Regressionen abgesichert.

## FMHC-17 CP5.1 – Endgeräte-Abfragekorrekturen

- Vorprüfung und genaue Blockierungsgründe aus geschütztem Inventar/Identitätsevidenz statt Dashboard-Abhängigkeit, begrenzte Neubindung eines vorhandenen gepinnten IP-Endpunkts nur für den aktuellen Abruf. Kein Trust-Enrollment oder persistierte Bindungsänderung. Pseudonymisierter Anfrage-/Auswahl-Scope im Export; fehlende vs. mehrdeutige Assoziation und LAN-Anwendbarkeit getrennt. Native AP-Read-Abnahme offen.

## FMHC-17 CP5 – Endgeräte-Erkennung und Telemetrie

- Separater manueller temporärer Master-Snapshot für Endgeräte, AP/Band-Zuordnung und gerichtete PHY-/Signal-Evidenz. Ausgewählte Assoziation über bereits gebundenen vertrauenswürdigen AP lesend prüfen, mit Zeit-/Operationsbudget und genau einem Peer-Aufruf. Ungeklärte Felder bleiben unbekannt; keine Pings, dauerhafte Client-Historisierung, Health-/Sollprofil- oder Recovery-Aktion. Native Feld-/Freshness-Qualifikation offen.

## FMHC-17 CP4 – Dashboard-Korrekturen D01–D03

- Healthstatus von manuellen Sollbeobachtungen und Abdeckung getrennt; unbekannte Aktivität bleibt explizit. Logische Gerätepaarungen mit Band-/Link-Drilldown, qualifizierte gerichtete PHY-Summen, nach belegter Kaskadentiefe/Alias und Band gruppierte Sollwertübersicht. Keine Änderung gespeicherter Sollwerte oder Messidentitäten; keine neue Health Engine oder Geräteabfragen. Native Abnahme offen.

## FMHC-17 CP2 – Sollwert- und UI-Nacharbeit

- Manuelle per Link/Band geschützte Sollwerte, unmittelbare Soll/Ist-Erklärung, Geräteaggregation einschließlich Master, getrennte Bandlabels und wirksamer SVG-Zoom, begrenzter pseudonymisierter Dashboard-Evidenzexport. Keine Lernphase für Ampel; Rot mangels freigegebener Regel inaktiv. Native Abnahme offen.

## FMHC-17 – Dashboard 2.0 (Entwicklung)

- Dynamische grafische Mesh-Startansicht mit separatem Geräte-/Link-Drilldown, Messkennzahlen, selektiven Verläufen und eingeklappter Expertenevidenz. Bestehende Health-, History-, Identity- und Sicherheitsverträge bleiben unverändert. Standardpause 60 Sekunden nach Zyklusende; native UI-Abnahme offen.

## FMHC-13 – Extended Capability Discovery (Entwicklung)

- Separater lesender Capability-Lauf mit Feldkatalog, begrenzter gezielter Peer-Breitenabfrage und separatem Export; keine Health-/History-/Scheduler-Änderung. Reale Gerätequalifikation ausstehend.

Änderungen werden chronologisch, neueste zuerst, dokumentiert. Semantische Release-Versionen sind vorgesehen, aber noch nicht vergeben.

## [Unreleased] – 2026-12-14

### Added
- FMHC-13 Iteration 3: unterstützte Streams pro Breite und sichere Tabellenformdiagnose, zusätzliche dokumentierte Funk-/Steering-Kontexte, vorhandene Peer-Speed-/Signal-Rohwerte und AP-Service-Eigenschaften mit getrenntem Scope, feste Kandidaten-Präsenzdiagnostik für aktive Streams/Signalflags/Fehler-/Traffic-Zähler ohne Rohwerte. Keine zusätzlichen Abfragen, kein History-/Health-/Recovery-Eingriff; native Qualifikation offen.

### Changed
- FMHC-13 / Extended Discovery iteration 2: directional peer binding with exact BSSID and verified service channel, explicit same-node non-link MLD alias handling, granular rejection reasons and manufacturer RTT timestamp age (clock alignment and path unknown). No new SOAP action, target, scheduler, history or recovery. Actual 5-GHz capability remains subject to device practice.

### Added
- FMHC-10 / M07: lokale Health-Übersicht mit aufklappbaren Linkdetails, abgeleitete Topologie mit getrennten Funkverbindungen, Mbit/s-Anzeige, selektierbarer Verlauf mit expliziten Datenlücken und Vergleichsgrenzen, Ereignisse und getrennte lokale Einrichtung. Begrenzte read-only Historienprojektion; M06-Bewertungslogik, Monitoring, Trust-Gates und Dateischemas unverändert.

### Added
- FMHC-9 / M06: serverseitige beobachtende Health Engine aus begrenzter verifizierter M03-Historie, individuelle gerichtete Median/MAD-Referenzen mit separatem Dreierfenster, Trend-/Persistenz- und Rate-/Signal-Korrelation, abgeleitete Parent-Pfad-Hinweise, Frische-/Vergleichsgrenzen und minimales lokales Dashboard. Keine neuen Netzwerkabfragen, Profil-/History-Schemaänderungen oder Recovery. Experimentelle Parameter, Langzeitkalibrierung offen.

### Added
- FMHC-8 / M05: konfigurierbares Zertifikatsvertrauen (manuell als Default; automatische Annahme nur nach explizitem Opt-in), geschützte Herkunft und lokale Ereignisse, zielkorrelierte TLS-/Transport-/Auth-Diagnostik, credential-freie Zertifikatsbeobachtung. Exakter TLS-Pin bleibt erforderlich; keine Recovery.

### Added
- FMHC-7 / M04: explizit gestartetes, serverseitiges Monitoring mit konfigurierbarer Zykluspause, Stop/Shutdown-Cancellation, exklusivem Run-Owner, Historienintegration und optionalem rotierendem ICMP-Nachweis. Kein Autostart, Health oder Recovery.

### Changed
- FMHC-6 / PAL: plattformabhängiger Credential- und ICMP-Provider, zentrale Datenpfade, Lifecycle und Browserstart, Linux-Ping und Linux/MIPS-Cross-Build-Gate. Windows-DPAPI-Dateiformat und Sicherheitsgrenzen unverändert. OpenWrt-Schlüsselbackend und native Hardwarequalifikation noch offen.

### Added
- FMHC-5 / M03: lokale, komprimierte und versionierte Historie für normalisierte Telemetrie und Ereignisse inkl. Datenlücken. Prozessübergreifende Sperre, Prüfsummen, begrenzte Aufbewahrung, Status und expliziter begrenzter Export. Keine neuen Netzwerkabfragen oder automatische Überwachung.

### Added
- FMHC-4 / M02: versioniertes normalisiertes Messdatenmodell mit getrennten Geräte-, Interface-, Radio-Assoziations- und Link-Sichten; gruppierte gerichtete Linkraten, Unsicherheitsstatus, Beobachtungszeit und Topologievergleich im RAM. Separater bereinigter JSON-Export für M01-Abrufe. Keine dauerhafte Historie oder automatische Messung.

### Added
- FMHC-3 / M01: gezielter Mesh-Master-Telemetrieabruf mit vorhandener Parser-/TLS-/Reportlogik, begrenztem Zeitbudget und expliziter Dashboard-Aktion. Snapshot-Abrufzeit ist keine Hersteller-Messzeit; keine direkte Slave-Prüfung oder automatische Überwachung.
- Portable-only Download: kein ausgeliefertes Source-ZIP; interne reproduzierbare Clean-Builds, exakter SHA-256-Nachweis und Lizenzhinweise bleiben erhalten.

## [Unreleased] – 2026-12-11

### Added
- CP-17: persistentes DPAPI-v2-Mesh-Inventar, einmalige V1-Übernahme, automatisches Laden, Standard-/individuelle Zugangsdaten serverseitig, Dashboard/Inventar/Diagnose/Einstellungen, eindeutige Mehrfach-Zertifikatszuordnung nach Bestätigung, direkte Auth-/ICMP-/Durchsatz-Messaktionen und historische verifizierte Topologie.
- CP-16: separat bestätigter begrenzter TCP-Durchsatzversuch, authentifizierte Endpoint-Vorprüfung, Sender-/aggregierte Empfängerevidenz, keine Aktivierung oder Counter-Reset, kein automatischer Lasttest; reale Kompatibilität offen.
- CP-15: direkter Read-only-Start ohne globalen Bestätigungshaken und Auth-Test-Modal; zielbezogenes Startfeedback, sichere Validierungsfehler, serverseitige Lauf-ID für Bestätigung/Status/Ergebnis/Abbruch/Export, Schutz vor verspäteter Statusantwort und Erhalt der Eingaben bei Ablehnung. Separate Vertrauens- und Profilbestätigungen bleiben erhalten.
- CP-14: gezielte Authentifizierungsvorprüfung, HTTP/Digest-/SOAP-Klassifikation, unterdrückte geschützte Reads nach terminaler Ablehnung, Einzelgerätetest und bereinigte Authentifizierungsevidenz in UI/JSON/Markdown. Keine neuen Geräteaktionen.
- CP-13: gemeinsame Geräteübernahme und optionale gemeinsame Zugangsdaten, explizites Windows-DPAPI-Setup-Profil, unbestätigte TLS-Zertifikatsbeobachtung, unabhängige ICMP-Messung nach TR-064-Fehler, Zielversuchszuordnung und deklarierter Messstandort. Keine automatische Zertifikatsfreigabe. Praxisabnahme ausstehend.
- CP-12: lokale Zertifikatsprüfung und geführter Import, differenzierte Transportfehler, erfolgreicher Transportmodus, konservative Mesh-Schema-/Modellnormalisierung, paarweise Linkdaten und Radio-/Schnittstellenkontext, ungültige Kanalwerte als unbekannt; Praxisabnahme ausstehend.
- Private Eigennutzung ausdrücklich genehmigt; keine öffentliche Weiterverbreitung oder Open-Source-Freigabe. Deterministische Einbindung der originalen Go-1.27.5-Lizenz-/Patentdateien mit gepinnten Upstream-Blob-Hashes, SHA-256-Manifest, Packaging-Tests und Windows-ZIP-Verifikation. Keine neue externe Go-Modulabhängigkeit.
- FMHC-1 Work-Path: Capability-Discovery-Quellcode mit read-only TR-064, Mesh-Parser, pseudonymisiertem Bericht, Windows-ICMP, lokaler Weboberfläche und CI/Packaging. Qualifikation und Praxisabnahme noch offen.
- Sieben technische Detailentscheidungen für FMHC-1 freigegeben und dokumentiert: Go 1.27.5 exakt, Windows x64, portable EXE mit integriertem Webinterface, SemVer-Ziel v0.1.0, modulare Struktur, GitHub Actions und reproduzierbare ZIP-Artefakte mit SHA-256. Noch keine Implementierungs-/Build-Freigabe.
- FMHC-1 als Planungs-Issue mit technischer Spezifikation; Nutzerentscheidung für Go, lokales Webinterface und eigenständige Neuentwicklung dokumentiert. Keine Implementierungs- oder Build-Freigabe.
- Single Entry Point docs/INITIAL_PROMPT.md mit Bootstrap Completion Gate, Markdown-Katalog und GitHub-only Continuity.
- Adaptierte Engineering-, GitHub-, Release- und Reporting-Richtlinien aus Lenovo Boot Selector; Issue-basierter Work-Path, Rolling Comment, Chat-Provenienz, Archive-first- und Checkpoint-Verfahren. Keine Workflow-Implementierung.
- Initiale Projektbeschreibung und Zielsetzung für präventives, autonomes FRITZ!Mesh-Monitoring.
- Dokumentierte, vom Nutzer bestätigte Ausgangstopologie.
- Anforderungen, Architekturentwurf, Roadmap und read-only Capability-Discovery-Plan.
- Entwicklungs- und Sicherheitsregeln, Handover, projektspezifische .gitignore.

### Status
- Entwicklungsstand im Work-Path; Ziel v0.1.0, kein veröffentlichtes Release.
- Keine gerätespezifischen Fähigkeiten praktisch nachgewiesen.
- Keine Geräte- oder Repository-Konfiguration geändert; keine Recovery aktiviert.

### FMHC-17 / CP7.2 UX follow-up (development, qualification pending)
- Routine monitoring, end-device reads, extended discovery and local alias/reference/profile saves no longer repeat the explicit button confirmation. Active diagnostic/throughput, certificate, destructive/profile and private export confirmations remain.
- Per-requirement Soll status, independent Health, informative four-level dBm indicators with interactive legend; compact topology labels, rates and summary. No new device IO, persistence or Health/Recovery semantics. Manufacturer-assigned device icons remain open: documented DeviceClassUser candidate, no qualified live mapping and manufacturer graphics excluded by published guidance.

### FMHC-17 / CP7.2 UX stabilization (development)
- UX-10 keeps the last completed, same-session, freshness-bounded observation during collection; next projection and supporting evidence published together, no transient clearing while fetching; failures and session changes remain fail-closed. UX-11 automatic map fit, 5-percentage-point manual zoom, reset to Auto; resize and topology changes recompute fit, manual zoom retained. No device I/O, history or Health policy changes. Qualification pending.

- UX-12–14: band graphics show concrete configured deviations and per-side missing evidence, coverage counts and qualified reason explanations. Both expected peer query sides counted independently even if a row is absent. No Health verdict derived from manual targets.

- DATA-01/02 diagnostic-only: distinguish same-node MLD alias candidate and no verified eligible service match in the live evidence export, bound to existing skipped collector rows. No remote MAC gate relaxation, new queries, stored reason vocabulary or history schema changes. Native proof of actual availability remains open.
