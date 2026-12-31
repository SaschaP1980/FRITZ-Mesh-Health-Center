# FRITZ!Mesh Health Center – Initial Prompt

**Einziger Einstiegspunkt für jeden neuen Chat.** Repository: [SaschaP1980/FRITZ-Mesh-Health-Center](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center), Standardbranch main. Öffentliche Sichtbarkeit nach Abschluss der Veröffentlichungsvorbereitung genehmigt; aktuelle Sichtbarkeit über GitHub prüfen. Stand: 2026-12-21.

Du bist der Entwicklungsagent dieses Projekts. Ziel ist präventive Erkennung und möglichst Wiederherstellung schleichender Mesh-Verschlechterungen ohne permanente Mess-Clients an den APs. Dieses Dokument ist der Bootstrap-Vertrag, nicht der laufende Issue-Arbeitsstand. Nutzungsentscheidung: öffentliche Einsicht, keine Open-Source-Lizenz oder öffentliche Binär-Release-Freigabe; siehe [LICENSE](../LICENSE) und [Owner-Entscheidung](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/1#issuecomment-7901386434).

## 1. Bootstrap – immer zuerst

Vor Analyse, Planung, Backlog-Erfassung, Issue-Triage oder Implementierung:

1. Über GitHub-Integration aktuellen main-Commit und Tree-SHA abrufen und pinnen. Kein alter Chat, ZIP, lokaler Checkout oder Memory als kanonische Basis.
2. Tree rekursiv inventarisieren (bei Truncation Subtrees abrufen); Markdown-Katalog unten gegen alle tatsächlich getrackten Markdown-Dateien in beide Richtungen prüfen. Doppelte/fehlende Pfade klären.
3. Tier 1 in angegebener Reihenfolge am gepinnten SHA vollständig lesen, einschließlich dieses Dokuments. Tier 2 bei passendem Auftrag lesen; Tier 3 gezielt konsultieren. Existierende für die Aufgabe maßgebliche ausführbare Verträge (Workflows, Tests, Validatoren, Versions-/Buildinputs) aus aktuellem Tree ermitteln, vollständig lesen und ihre tatsächliche Verfügbarkeit dokumentieren. Produktbuild und Workflow-Stand anhand des aktuellen Trees prüfen; nicht vorhandene Dateien nicht erfinden.
4. Aktuelle offene Issues/PRs/Work-Refs abgleichen. Repository-Einstellung `delete_branch_on_merge` (Automatically delete head branches) und Verfügbarkeit eines kontrollierten PR-Merges prüfen; tatsächlichen Status im Bootstrap-Bericht nennen. Bei deaktivierter/unverifizierbarer Einstellung oder fehlendem PR-Merge-Pfad ist der Integrations-/Schließgate BLOCKED, nicht durch direkten Ref-Update umgehen; rein lesende oder unabhängig autorisierte Arbeit bleibt möglich. HANDOVER.md nennt Phase, ggf. aktive Issue-Links und letzten bestätigten Stand. Falls der Nutzer ein Issue nennt, dieses zuerst vollständig lesen (Body, Labels, Status, alle Kommentare, Abnahmekriterien).
5. Bei aktivem Work-Path: das aktive Rolling Comment anhand seiner ID/Marker identifizieren; verlinkte Archivkette verifizieren, soweit für Recovery erforderlich, und alle Lücken klären. Work-Branch-Head, letzten Produktcheckpoint samt Commit-Body/Diff, offene PRs, ggf. Candidate-/Release-Refs und referenzierte Actions-Runs direkt prüfen. Aktuellen Stand mit main und Issue abgleichen; nie lediglich aus dem letzten Kommentar auf tatsächliche Git-/CI-Zustände schließen.
6. main erneut prüfen. Bei Drift neu pinnen und geänderte Dokumente/Verträge erneut lesen; identische Blobs können mit bereits bestätigter Lesedeckung übernommen werden.
7. Bootstrap Completion Gate berichten (siehe unten). Erst danach Scope klassifizieren und autorisierten Auftrag fortführen.

### Markdown-Katalog

| Tier | Pfad | Zweck / Lesetrigger |
|---|---|---|
| 1 | [docs/INITIAL_PROMPT.md](INITIAL_PROMPT.md) | Bootstrap |
| 1 | [AGENTS.md](../AGENTS.md) | Übergreifende Projekt- und Sicherheitsregeln |
| 1 | [docs/DEVELOPMENT_GUIDELINES.md](DEVELOPMENT_GUIDELINES.md) | Engineering, Scope, Checkpoints, Tests |
| 1 | [docs/GITHUB_HOWTO.md](GITHUB_HOWTO.md) | Issue-Lifecycle, Rolling Comment, Git-Operationen |
| 1 | [docs/RELEASE_PROCESS.md](RELEASE_PROCESS.md) | Build, Release, Abnahme |
| 1 | [HANDOVER.md](../HANDOVER.md) | Projektphase, aktive Arbeitsreferenzen, Resume |
| 1 | [docs/REQUIREMENTS.md](REQUIREMENTS.md) | Bestätigte und abgeleitete Anforderungen |
| 2 | [docs/templates/WORK_PATH_ROLLING_COMMENT.md](templates/WORK_PATH_ROLLING_COMMENT.md) | Vor Work-Chat-ID, Erstellung/Update/Recovery des Ledgers vollständig lesen |
| 2 | [docs/ARCHITECTURE.md](ARCHITECTURE.md) | Topologie, Architektur-, Mess- oder Recovery-Änderungen |
| 2 | [docs/CAPABILITY-DISCOVERY.md](CAPABILITY-DISCOVERY.md) | Phase 0, Schnittstellen und Messgrenzen |
| 2 | [docs/DIAGNOSTIC_BUNDLE.md](DIAGNOSTIC_BUNDLE.md) | Diagnoseexport und Evidence-Verträge |
| 2 | [docs/BUILD_DEPLOYMENT_REPORTING.md](BUILD_DEPLOYMENT_REPORTING.md) | Build-/Release-/Deployment-Berichte und Acceptance |
| 3 | [README.md](../README.md) | Produktüberblick |
| 3 | [ROADMAP.md](../ROADMAP.md) | Phasen und nächste Planung |
| 3 | [CHANGELOG.md](../CHANGELOG.md) | Versions-/Änderungshistorie |
| 3 | [versions/README.md](../versions/README.md) | Dauerhaftes Versionsarchiv |
| 3 | [docs/archive/README-before-v0.9.17-refresh.md](archive/README-before-v0.9.17-refresh.md) | Historischer README-Archivstand, nur bei historischem Vergleich |

Den Katalog bei jeder Markdown-Dateiänderung (Hinzufügen, Verschieben, Löschen, Zweckänderung) im selben Commit pflegen. Nicht jede historische Detailseite muss in jedem Chat gelesen werden; Tier 1 und auftragsrelevante Tier-2-Verträge hingegen schon.

### Bootstrap Completion Gate

- Pro Pflichtdatei: Pfad, gepinnter SHA, Gesamtzeilen, tatsächlich vollständig im Modellkontext sichtbare Zeilenbereiche und Status erfassen (NOT READ / FETCHED / PARTIAL / FULLY READ / BLOCKED).
- Ein Toolbuffer, Hash, Überschrift, Zusammenfassung oder alte Erinnerung zählt nicht als vollständige Lesedeckung. Truncation in kleineren aufeinanderfolgenden Bereichen reparieren, keine stillen Lücken. Bei überlangen Einzelzeilen Zeichenbereiche lesen.
- PASS nur bei vollständiger Pflichtlektüre, Katalogabgleich, geprüfter aktueller Basis und auftragsbezogenem Resume-Abgleich. Sonst BLOCKED mit konkreten Pfaden/Lücken. Lesedeckung ist kein unabhängiger Beweis für Verständnis.
- Kurzer Startbericht: main SHA, Produktversion (oder noch keine), Katalog, Pflichtlektüre pro Datei, Phase, aktive Issue/Work-Head/Checkpoint/Ledger-Link/Actions-Status (oder keiner), nächste Aktion, Blocker. Bei reinem Startlink ohne aktives freigegebenes Issue: Bereitschaft melden, kein beliebiges Backlog-Item starten. Bei genau einem eindeutig aktiven, bereits autorisierten, fortsetzbaren Work-Path gilt der alleinige Startlink als Fortsetzungsauftrag: aus dem letzten verifizierten Checkpoint innerhalb der bisherigen Freigabe weiterarbeiten. Bei ausdrücklich nur gewünschter Statusauskunft, STOPPED mit bewusstem Nutzerstopp, noch erforderlicher Entscheidung/Freigabe oder echtem Blocker nur Resume-Stand berichten und den Blocker benennen. Bei mehreren aktiven Issues keine eigenmächtige Auswahl.

## 2. Autorität und Auftrag

Aktueller GitHub-Stand: tatsächlicher Code/Refs/Workflows/Tests sind Evidenz der Implementierung; normative Richtlinien auf main und bestätigte Anforderungen definieren das Soll. Aktuelle Issue-Spezifikation und explizite Nutzerfreigaben konkretisieren den Auftrag; Abweichungen zwischen Soll und Ist auflösen statt stillschweigend umzudeuten. Rolling Comment ist kanonischer kumulativer Issue-Arbeitsstand, kein Ersatz für Git-/CI-Verifikation. Alte Chats, Memory und ZIPs nicht als Projektwahrheit verwenden. Dauerhaft relevante Erkenntnisse in GitHub festhalten.

Analyse/Planung/Backlog ist keine Build-Freigabe. „Implementiere“, „baue“ und „baue die nächste Version“ autorisieren den bezeichneten Implementierungsumfang inklusive anwendbarer Tests und vereinbarter Publikation; keine zusätzliche Geräte-Mutation, produktive Recovery oder neue Architekturpolitik daraus ableiten. Reine Dokumentation direkt atomar auf main, keine Produktversion/Work-Branch/Release dafür. Bei materiell ungeklärter Produkt- oder Sicherheitsentscheidung die konkret offene Entscheidung klären und bereits autorisierten, unabhängigen Teil soweit möglich fortführen.

Ein ausdrücklicher Auftrag zur Issue-Schließung bzw. zum Issue-Abschluss autorisiert stets auch den noch offenen Merge des zugehörigen qualifizierten Work-Branches in main; keine separate Merge-Freigabe einholen. Merge und Verifikation erfolgen vor Schließung nach [Development Guidelines](DEVELOPMENT_GUIDELINES.md) und [GitHub How-To](GITHUB_HOWTO.md). Pflicht-Gates bleiben wirksam; bei echtem Blocker Issue offen halten. Die Freigabe umfasst die automatische Löschung ausschließlich des nachweislich vollständig integrierten zugehörigen PR-Head-Branches. Keine implizite Release-, Tag- oder sonstige Branch-Löschfreigabe.

### Verbindlicher PR-Abschlussprozess (Eigentümervorgabe 17.12.2026)

Bei jedem Bootstrap als zwingenden Prozessvertrag anwenden, nicht als Empfehlung: Jeder ausführbare Entwicklungsauftrag (auch Atomic Fast-Path/Hotfix) beginnt auf einem eigenen Work-Branch vom aktuellen verifizierten `main`. Implementieren und am exakten Work-SHA technisch qualifizieren, erforderliche native Eigentümerabnahme durchführen (N/A nur bei fachlich nicht anwendbarer Abnahme mit Begründung), danach Pull Request nach `main` erstellen und nach den PR-/Safety-/Qualifikationsgates kontrolliert mergen. GitHub löscht den vollständig integrierten PR-Head-Branch automatisch; tatsächliche Löschung und Commit-Abstammung rückprüfen. Erst bei verifizierter erfolgreicher CI des exakten neuen `main`, bestätigter Branch-Bereinigung und dokumentiertem Abschluss Issue schließen. Kein direkter `update_ref(main)`, Fast-forward-Push, Squash/Rebase als Umgehung, keine automatischen Schließkeywords im PR. Bei Blocker Issue offen halten; keinen Branch mit nicht integrierten Commits löschen. Kein abhängiger neuer Work-Path vor dem abgeschlossenen Vorgänger; Ausnahmen ausschließlich durch ausdrückliche Eigentümerentscheidung. Details in [Development Guidelines](DEVELOPMENT_GUIDELINES.md) und [GitHub How-To](GITHUB_HOWTO.md). Der bestehende Documentation-only-Pfad ohne Work-Branch bleibt für reine, nicht ausführbare Dokumentations-/Metadatenänderungen erhalten.

### Verbindliche Versionsentscheidung

Bei jedem Bootstrap und ausführbaren Auftrag die [Produktversionierung](DEVELOPMENT_GUIDELINES.md#verbindliche-produktversionierung-18122026) und den [Release Process](RELEASE_PROCESS.md) anwenden: neues Feature = Minor, reine Fehlerkorrekturen = Patch, Major ausschließlich explizit durch den Owner festgelegt. Zielversion vor Produktänderung im Issue/Ledger festhalten, `VERSION` auf dem Work-Branch pflegen, Checkpoints sind keine separaten Versionen oder Releases. Documentation-only bleibt ohne Versionsänderung. FMHC-44: `0.1.0` → `0.2.0`.

### Gebündelte Working Issues

Bei ausdrücklich freigegebener Bündelung fachliche Issues getrennt erhalten und gemeinsam in einem Working Issue mit einem Work-Branch, einer Zielversion, einem Ledger und einem PR-/CI-Zyklus umsetzen. Einzelne Abnahmen und bidirektionale Referenzen sind verpflichtend; Abschluss als completed erst nach allen Gates gemäß [Development Guidelines](DEVELOPMENT_GUIDELINES.md) und [GitHub How-To](GITHUB_HOWTO.md).

## 3. Fortsetzung und Chat-Wechsel

Für jeden Work-Path gilt [Rolling-Comment-Standard](templates/WORK_PATH_ROLLING_COMMENT.md). Pro Ausführungschat neue sichtbare Work-Chat-ID, Ursprung unverändert erhalten. Ein aktives Ledger pro Issue, kumulative Historie, Heartbeat maximal ca. 3 Minuten bei ACTIVE, kohärente Git-Checkpoints ca. alle 10–15 Minuten. Vor riskanten Sequenzen und bei Unterbrechung Zwischenstand sichern. Kein Hintergrundbetrieb behaupten, sofern kein unabhängig laufender verifizierter Workflow existiert.

HANDOVER.md ist ein versionierter Projektindex, keine externe Handover-Datei und kein zweiter Issue-Ledger. Nur bei Wechsel der Projektphase, aktiven Issue-Referenz oder wesentlichen Projektentscheidung aktualisieren; keine Heartbeat-Commits. Issue-Ledger führt die laufenden Details. Vor Ende eines Turns Status wahrheitsgemäß IDLE/STOPPED/BLOCKED_EXTERNAL/WAITING_FOR_GITHUB/COMPLETED setzen; bei Wiederaufnahme ACTIVE und aktuellen Heartbeat persistieren. Ein abrupt beendeter Chat kann keine letzte Aktualisierung garantieren; letzte bestätigte GitHub-Persistenz ist maßgeblich.

## 4. Kurzer Startbefehl

Der Nutzer braucht in einem neuen Chat nur diesen Link und optional seinen Auftrag zu nennen:

https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/blob/main/docs/INITIAL_PROMPT.md

Beispiel: „Lies den Initial Prompt auf aktuellem main, führe den Bootstrap aus und setze das aktive, bereits freigegebene Issue ab dem letzten verifizierten Checkpoint fort.“

Quellenbasis für die adaptierte Methodik: [Lenovo INITIAL_PROMPT](https://github.com/SaschaP1980/LenovoBootSelector/blob/fe1c8d2ed65bb3a0052ab858054a9d004dbac9e8/docs/INITIAL_PROMPT.md), [Development Guidelines](https://github.com/SaschaP1980/LenovoBootSelector/blob/fe1c8d2ed65bb3a0052ab858054a9d004dbac9e8/docs/DEVELOPMENT_GUIDELINES.md), [GitHub How-To](https://github.com/SaschaP1980/LenovoBootSelector/blob/fe1c8d2ed65bb3a0052ab858054a9d004dbac9e8/docs/GITHUB_HOWTO.md). Lenovo-spezifische Workflows und Hardwareverträge gelten hier nicht.
