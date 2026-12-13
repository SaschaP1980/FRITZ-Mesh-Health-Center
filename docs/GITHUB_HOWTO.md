# GitHub How-To

Stand 2026-12-11. Adaptiert aus [Lenovo GitHub How-To](https://github.com/SaschaP1980/LenovoBootSelector/blob/fe1c8d2ed65bb3a0052ab858054a9d004dbac9e8/docs/GITHUB_HOWTO.md) und [Development Guidelines](https://github.com/SaschaP1980/LenovoBootSelector/blob/fe1c8d2ed65bb3a0052ab858054a9d004dbac9e8/docs/DEVELOPMENT_GUIDELINES.md). Keine Lenovo-Automation voraussetzen.

## Kanonische Quelle und Issue-Lifecycle

Bootstrap nach INITIAL_PROMPT. GitHub ist alleinige dauerhafte Entwicklungsbasis; keine externen Handover-ZIPs oder Chat-Historie erforderlich. Issues sind Backlog, Akzeptanzvertrag und Audit-Trail. Vor Implementierung vorhandene Issues suchen, Body/Kommentare/Status mit aktuellem main abgleichen, keine Duplikate oder bereits erfüllte Arbeit neu implementieren.

Projektspezifischer Präfix **FMHC**. Reguläres Issue: `[FMHC-<GitHub-Issue-Nummer>] Titel`, Work-Branch: `work/FMHC-<GitHub-Issue-Nummer>`. Keine separate Nummernfolge. Echte Parent-Epics: `[Epic] Titel`, konkrete Kinder jeweils nummeriert. Bei Erstellung Nummer aus Antwort lesen, Titel sofort aktualisieren und unabhängig gespeichertes Issue samt Titel und Metadaten rücklesen, bevor nächstes Issue erstellt wird. Bei Abbruch bestehendes Issue reparieren statt duplizieren.

Planung/Backlog bleibt Planung. Explizite Implementierungsfreigabe dokumentieren, nativen Status In progress setzen und readback, soweit verfügbar; kein Done vor Abschluss. Wenn Connector keinen Statuswrite anbietet, tatsächlichen Status und Einschränkung berichten, Nutzer kann Dropdown ändern. Keine simulierten Statuslabels oder fiktiven Automationsbefehle. Für freigegebene Implementierung ist die im Issue belegte Freigabe verbindlich; ein fehlendes natives Status-Feature allein blockiert die Arbeit hier nicht. Keine LBS-Status-Workflows vorhanden.

Issue während Umsetzung, Fehlerkorrektur und offener erforderlicher Abnahme offen halten. Nach technischer Publikation/Verifikation und ggf. ausdrücklich vereinbarter Praxisabnahme abschließen; Dokumentations-Issues nach verifiziertem Dokumentcommit ohne Release. Direkt zugehörige Regressionen am ursprünglichen Issue wiedereröffnen, andersartige Probleme separat erfassen. Abschluss/Statuswechsel unabhängig prüfen. Kein neuer Abschlusskommentar, wenn terminales Rolling Comment bereits alles enthält.

### Verbindliche Merge-/Schließreihenfolge (13.12.2026)

Ein ausdrücklicher Nutzerauftrag, ein Issue zu schließen bzw. abzuschließen, enthält automatisch die Freigabe für dessen noch ausstehenden Merge nach `main` (siehe [Development Guidelines](DEVELOPMENT_GUIDELINES.md)). Kein separates Nachfragen nach einer Merge-Freigabe. Bei reinem Planungs-/Statusauftrag oder bloßem Upload von Abnahmedaten liegt dagegen noch kein Schließauftrag vor.

1. Tatsächlichen Issue-, Work-Branch-, main- und ggf. PR-Stand sowie die erforderlichen Test-/Abnahmenachweise am exakten Stand prüfen. Bereits integrierte Arbeit nicht erneut mergen. Bei Dokumentations-/Planungs-Issue ohne offenen Work-Branch ist kein Merge erforderlich.
2. Zugehörigen qualifizierten Work-Stand vor Schließung in main integrieren; neuere main-Änderungen und normative Projektregeln erhalten, Konflikte fachlich auflösen. Keine Force-Updates. Bei geändertem Merge-Tree betroffene Qualifikation gemäß Development Guidelines erneuern; erforderliche Gates nicht überspringen.
3. Tatsächlichen main-Head, Integration des zugehörigen Work-Stands, Merge-Diff und erforderliche CI-/Abnahmenachweise unabhängig verifizieren. Bei einem echten Blocker Issue offen halten, konkrete Ursache und verbleibende Schritte dokumentieren.
4. Erst danach Abschlussnachweise, terminales Rolling Comment (falls vorhanden), HANDOVER und ggf. Steuerungs-Epic aktualisieren, Issue schließen und tatsächlichen Status rücklesen. Kein Release, Tag, Branch-Löschung oder Merge anderer Issues ohne entsprechende Freigabe.

## Work-Path Rolling Comment

Normative Struktur und Statusdefinitionen: [Template](templates/WORK_PATH_ROLLING_COMMENT.md). Genau ein aktives Rolling Comment pro Work-Path-Issue (Marker FMHC_ROLLING_LEDGER_V1), ursprüngliche Comment-ID behalten. Work-Chat-ID je Ausführungschat. Aktive und historische Evidenz nicht nur als Chattext halten. Heartbeat ca. alle 3 Minuten bei ACTIVE; ab ca. 3 Minuten missed, ab ca. 5 Minuten ohne direkt verifiziert laufenden Actions-Run als unterbrochen behandeln. Checkpoints separat auf Work-Branch.

### Aktueller manueller Archive-first-Vertrag (keine gehostete Ledger-Automation)

Lenovo hat einen automatisierten archivierenden Writer mit Owner-Commands; FMHC hat diesen noch nicht. Bis eine eigene qualifizierte Implementierung existiert, gilt ausschließlich folgender **serialisierter Einzelschreiber-Prozess**:

1. Vor erstmaliger Erstellung alle Issue-Kommentare prüfen, genau einen aktiven Marker als erste nichtleere Zeile des Kommentars zulassen (Marker innerhalb eines archivierten JSON-Bodys sind keine aktiven Ledger); ID aus Antwort und Readback sichern. HANDOVER ggf. auf Issue/aktives Ledger verlinken. Keine zweite aktive Kopie.
2. Vor Update aktives Comment inklusive ID, Body und updated_at lesen, verlinkte Archivkette und relevante Git-/CI-Evidenz prüfen. Neue vollständige aktive Revision vorbereiten (kein bloßer Delta-Text); bestehenden Archivkopf erhalten, singleton Blöcke ersetzen, Versuche nummeriert behalten.
3. **Vor jedem Ersetzen** exakten alten Body als unveränderlichen Archivkommentar auf demselben Issue sichern. Archivkommentar beginnt mit dem eigenständigen Marker FMHC_LEDGER_ARCHIVE_V1 und enthält Ledger-ID, Revisionsnummer, Quell-Updated-at, Vorgänger-Archiv-ID (oder none) und verlustfrei JSON-escaped alten Body (JSON-String, keine Kürzung). SHA-256 des UTF-8-Bodys wenn tatsächlich berechenbar dokumentieren, sonst ausdrücklich nicht berechnet; exakte String-Gleichheit beim Rücklesen ist Pflicht. Nach Erstellung Archiv-ID, Verknüpfung und vollständige Dekodierung unabhängig rücklesen; alter Body muss exakt übereinstimmen. Archivkommentare nie bearbeiten/löschen. Keine sensiblen Daten im Ledger.
4. Aktiven Kommentar vor PATCH erneut lesen: ID, Body, updated_at müssen unverändert sein; bei Drift abbrechen und abgleichen. Neue Revision mit Archivkopf auf gerade verifizierte Archiv-ID und konsistentem Revisionszähler per Update derselben Comment-ID schreiben. Vollständigen neuen Body unabhängig rücklesen und Vergleich durchführen. Bei unklarer Mutation erst lesen; kein blindes Wiederholen. Orphan-Archiv markieren und bei Recovery abgleichen, niemals löschen.
5. Serialisiere alle GitHub-Mutationen; kein paralleler manueller/Agent-/Workflow-Writer. REST-Updates sind kein atomarer Compare-and-Swap. Vor-/Nachprüfung mindert, eliminiert aber nicht das Race-Risiko. Bei konkurrierendem Writer, fehlender Archivkette, Korruption, unklarer Identität, fehlendem Schreibzugriff oder Kapazitätsgrenze BLOCKED/STOPPED melden und nicht überschreiben.
6. Aktiver Body soft 20.000 UTF-8-Bytes, hard 32.000; Archiv-JSON plus Metadaten konservativ unter 60.000 UTF-8-Bytes und GitHub-Limit halten; exakte Länge soweit technisch messbar. Bei drohender Grenze aktuelle Fakten komprimieren, verifizierte Archivkette vollständig behalten. Passt die exakte Vorrevision nicht in einen Archivkommentar, blockieren und segmentierten Writer gesondert einführen; niemals abschneiden. Soft/hard Werte sind FMHC-Startkonventionen, nicht Lenovo-Grenzen. Auch reine Heartbeats archivieren; Updates mit echten Findings bevorzugen.
7. Vor Ende der Interaktion wahrheitsgemäßen Agent-State/Next action persistieren, soweit Zugriff möglich. WAITING_FOR_GITHUB nur mit exakter Run-ID und unabhängig geprüftem queued/in_progress. Externe Störung nur bei beobachteter Evidenz als BLOCKED_EXTERNAL bezeichnen; keine Retry-Spam, keine behauptete Persistenz bei Fehler.

Vor paralleler oder maschineller Ledger-Pflege muss ein eigener archivfähiger Writer mit Lease-/Konfliktprüfung, Größen-/Integritätsregeln, Audit und Recovery-Tests implementiert und praktisch qualifiziert sein. Bis dahin kein LBS-Owner-Command, keine automatische Archivbereinigung und kein Release-Intent-Workflow. Status der manuellen Kommentar-Operationen in FMHC: Richtlinie, noch nicht an einem realen Issue ausgeführt.

## Git-Operationen und Abbruch

Connector-first, Clone optional. Aktuelle Refs/Tree pinnen; benötigte Dateien lesen; Änderung lokal vorbereiten und Diff prüfen; Blobs/Tree/Commit zusammenhängend erstellen; Ref mit erwartetem Head und ohne Force-Update bewegen; unabhängig Head und geänderte Dateien/Compare prüfen. Pro Orchestrierungsblock kleine begrenzte Phasen (typisch ca. 5–8 Aktionen), insbesondere Schreiboperationen seriell. Keine unreferenzierten staging-Commit-Ketten; ein kohärenter Checkpoint pro Gate.

Bei Fehler/Abbruch mögliche Teilausführung annehmen: Refs, Issue/Comment und betroffene Objekte neu lesen, erst dann fehlende Operation ausführen. Unreferenzierte Objekte sind kein publizierter Stand. Keine History-Rewrites, Branch-Löschung oder Force-Push ohne autorisierten und verifizierten Grund. Wenn Clone/ZIP-Materialisierung nicht verfügbar, nicht mehrfach dieselben Routen probieren; via Connector weiterarbeiten und für Vollworktree-Tests qualifizierte GitHub Actions nutzen, sobald vorhanden. Kein altes ZIP als Ersatz. Fehlende Tests bleiben NOT RUN/BLOCKED.

## Fortsetzung

Aktuellen main-SHA, Issue/alle Kommentare, Ledger und Archivkette, Work-Head, letzten Checkpoint, PRs/Release-Refs und relevante Actions direkt abgleichen. Verifizierten Zustand rekonstruieren, neue Work-Chat-ID erfassen, NEXT action ausführen nur innerhalb Freigabe. HANDOVER als Projektindex bei Aktivierung/Abschluss eines Issues pflegen, nicht als zweites Journal. Wenn zwei aktive Issues vorliegen und kein Scope genannt ist, beide nennen, keines willkürlich auswählen.
