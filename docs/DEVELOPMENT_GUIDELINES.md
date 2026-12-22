# Development Guidelines

Stand 2026-12-22. Normativer Engineering-Vertrag, adaptiert aus [Lenovo Boot Selector Development Guidelines](https://github.com/SaschaP1980/LenovoBootSelector/blob/fe1c8d2ed65bb3a0052ab858054a9d004dbac9e8/docs/DEVELOPMENT_GUIDELINES.md) und [Initial Prompt](https://github.com/SaschaP1980/LenovoBootSelector/blob/fe1c8d2ed65bb3a0052ab858054a9d004dbac9e8/docs/INITIAL_PROMPT.md). FRITZ!-Sicherheitsinvarianten in [AGENTS.md](../AGENTS.md) bleiben uneingeschränkt wirksam.

## Scope und Freigabe

Bootstrap nach INITIAL_PROMPT vor jedem Auftrag. Zuerst Dokumentation/Planung vs. ausführbare Änderung klassifizieren, dann Entwicklungsweg. Keine automatische Umsetzung von Backlog oder Analyse. Materielle Entscheidungen zu Defaults, Datenmigration, Kompatibilität, Persistenz, destruktiven Aktionen, Authentifizierung oder Recovery-Sicherheit vor Implementierung klären und dauerhaft erfassen. Tests ersetzen keine Produktentscheidung.

- Documentation-only: Markdown/Issue-Metadaten ohne Änderung von Runtime, Tests, Workflows, maschinenverarbeiteten Release-Inputs oder Paketinhalt. Ein atomarer Commit auf verifiziertem main, keine Produktversion, keine Work-Branch/Candidate/Release.
- Work-Path: größere, mehrphasige oder riskante ausführbare Arbeit, Architektur, Migration, Recovery, Safety, Major/Minor sowie ausdrücklich mehrphasige Patch/Hotfix-Arbeit. Issue und Work-Branch plus Rolling Comment verpflichtend. Bei unklarer Dauer oder realistischer Chat-Übertragung Work-Path bevorzugen.
- Atomic Fast-Path: klar begrenzte, kurze Patch/Hotfix-Änderungen mit atomarem Diff und fokussierter Validierung, sofern keine Work-Path-Risiken bestehen. Bei zunehmendem Umfang vor weiteren Änderungen zu Work-Path eskalieren und Begründung festhalten. Auch hier Issue-zugeordneter Work-Branch von aktuellem main, PR-Integration und alle Abschlussgates verpflichtend; nur der Umfang von Checkpoints/Ledger kann bei tatsächlich atomarer Arbeit reduziert sein. Versionsschema und tatsächliche Release-Gates gemäß den folgenden Abschnitten anwenden; technische Verfügbarkeit direkt verifizieren.

**Issue-Schließauftrag umfasst Merge (Eigentümervorgabe 13.12.2026):** Fordert der Eigentümer ausdrücklich die Schließung bzw. den Abschluss eines Issues, ist damit immer auch der noch ausstehende Merge des zugehörigen fertiggestellten, qualifizierten Work-Branches in `main` autorisiert. Eine separate Merge-Freigabe ist nicht einzuholen. Der Merge ist vor der Issue-Schließung gemäß [GitHub How-To](GITHUB_HOWTO.md) durchzuführen und zu verifizieren. Bestehende verpflichtende Qualitäts-, Sicherheits- und Abnahme-Gates bleiben wirksam; bei einem echten Merge-/Qualifikationsblocker Issue offen halten und den konkreten Blocker melden. Die Freigabe umfasst die automatische Löschung des vollständig integrierten zugehörigen PR-Head-Branches. Kein automatischer Tag, Release, sonstige Branch-Löschung oder Merge fremder Issues aus dieser Freigabe ableiten.

## Verbindlicher Entwicklungsabschluss per Pull Request (17.12.2026)

1. Aktuellen `main` pinnen, Issue und Scope verifizieren, zugehörigen `work/FMHC-<Issue>` ausschließlich davon erstellen. Keinen weiteren abhängigen Work-Path auf einem offenen Feature-Branch beginnen; erst Vorgänger qualifizieren, integrieren, bereinigen und schließen. Abweichung nur nach ausdrücklicher Eigentümerentscheidung.
2. Implementieren, exakten Work-SHA technisch qualifizieren und erforderliche native Eigentümerabnahme vor Merge nachweisen. Nur fachlich nicht anwendbare native Prüfungen begründet N/A; niemals fehlende Abnahme als N/A oder PASS deklarieren. Testpaket ist kein Release.
3. Pull Request mit Base `main`, exaktem qualifiziertem Head, Issue-Referenz ohne automatische Closing-Keywords und dokumentierter Abnahme erstellen. Aktuellen main, erwarteten Head, Mergebarkeit, Diff, anwendbare PR-CI und erforderliche Freigaben direkt prüfen; bei Drift oder geändertem produktrelevantem Merge-Tree betroffene technische/native Qualifikation erneuern. Kontrollierter Merge mit Erhalt der Work-Commit-Historie (Merge-Commit); keine direkten main-Ref-Updates, kein Force, kein Squash/Rebase als Ersatz.
4. Repository-Einstellung `delete_branch_on_merge=true` vor Merge verifizieren. GitHub-Automatik löscht nur den integrierten PR-Head-Branch; tatsächliche Abwesenheit und vollständige Commit-Abstammung unabhängig prüfen. Bei nicht erfolgter Löschung Grund klären und autorisierte sichere Bereinigung durchführen bzw. bei fehlender Schnittstelle Eigentümeraktion anfordern; keine Branches mit nicht integrierten Commits löschen, kein blindes Retry.
5. Exakten neuen main-SHA, Merge-Tree, vollständige Ancestry, Main-Push-CI und Branch-Bereinigung verifizieren. Erst dann Abschlussindizes, ggf. terminales Ledger und Issue-Schließung mit Readback. Bei pending/FAIL/BLOCKED bleibt das Issue offen. Keine vorzeitige automatische Issue-Schließung beim PR-Merge.
6. Reine Documentation-only-Änderungen gemäß enger Scope-Definition bleiben atomare direkte main-Dokumentationscommits ohne Work-Branch, Produktversion, native Produktabnahme oder Release. Diese Ausnahme gilt nicht für Runtime, Tests, Workflows oder Paketinputs.

Die operative Umsetzung und der Nachweisvertrag stehen im [GitHub How-To](GITHUB_HOWTO.md); Safety-, Release- und Abnahme-Gates bleiben unverändert.

## Verbindliche Produktversionierung (18.12.2026)

Die Produktversion folgt dem Schema `MAJOR.MINOR.PATCH`. Der Owner legt einen Major-Sprung ausdrücklich fest; er erfolgt niemals automatisch. Ein neues Feature oder eine funktionale Erweiterung erhöht MINOR und setzt PATCH auf null. Ausschließliche Fehlerkorrekturen erhöhen PATCH. Enthält ein Vorhaben Feature und Bugfix, zählt es einmal als Minor. Bei Major werden MINOR und PATCH auf null gesetzt.

Das Issue und das Work-Path-Ledger benennen den Ausgangsstand sowie die Zielversion vor Produktänderungen; `VERSION` ist der zentrale Maschineninput (ohne v-Präfix), `CHANGELOG.md` dokumentiert die Änderungen. Die Zielversion wird auf dem Work-Branch umgesetzt. Checkpoints, technische Korrekturen innerhalb desselben Vorhabens, CI-Wiederholungen und reine Dokumentation erzeugen keinen zusätzlichen Versionssprung. Checkpoint und exakten Source-SHA zusätzlich zur Version als Entwicklungsstand ausweisen. Keine Tag-/Release-Veröffentlichung ohne vollständige Qualifikation und erforderliche native Owner-Abnahme gemäß Release Process.

Erste Anwendung: [FMHC-44](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/44) ist ein Enhancement (Reconnect-Erweiterung einschließlich Regression); Ausgang `0.1.0`, Ziel `0.2.0`. Der Versionssprung auf dem Work-Branch ist kein veröffentlichtes Release.

## Engineering-Prinzipien

Clean Code, SOLID und pragmatisches DRY: kleine kohäsive Module, Domänennamen, explizite Abhängigkeiten, schmale Schnittstellen, testbare Verträge. Core/Health-Entscheidungen von Geräte-IO, Datenhaltung, Orchestrierung, Recovery-Policy, Ausführung und UI trennen. Single Responsibility, stabile Erweiterungspunkte ohne spekulative Frameworks, substituierbare Implementierungen, Interface Segregation, Dependency Inversion wo sinnvoll.

Gleiche Verantwortung und gleiche Regel zentralisieren; ähnliche Syntax allein ist kein Grund für eine gemeinsame Abstraktion. Unterschiedliche Sicherheitsgrenzen, Lebenszyklen, Failure-Semantik oder Änderungsgründe getrennt halten. Kleine explizite Duplikation ist besser als falsche Kopplung. Keine stilistische Refaktorierung, die Safety oder deterministische Builds schwächt.

Stabile Geräte-/Schema-/Konfigurationsidentitäten und Migrationen explizit berücksichtigen. Neue persistierte Felder: Default, Validierung, Altbestand, Upgrade/Rollback, Diagnose und Datenintegrität prüfen. Keine unbekannte Messgröße als Null oder Gesund interpretieren. Keine Rohdaten/Secrets ins Repository oder in Issue-Kommentare.

## Verbindliches Performance-Prinzip: Resource-Constrained First (22.12.2026)

Eigentümervorgabe: Performance-Awareness ist für sämtliche FMHC-Entwicklung verbindlich, bereits bei Planung, Architektur und Algorithmenwahl. Die FRITZ!Box 7362 SL unter OpenWrt ist die maßgebliche ressourcenbeschränkte Referenzplattform; Windows bleibt ebenfalls zu qualifizieren. CPU-Zeit und RAM sind knapp, USB-Kapazität vergleichsweise großzügig, interner Flash ist zu schonen. Zwei VPEs sind keine zwei unabhängigen physischen Kerne.

- Vor Implementierung Auswirkungen auf CPU-Zeit, RAM/Peak, I/O, Schreibvolumen, Netzwerkabfragen, Start-/Stop-Zeit, Zyklusdauer und UI-/Abfragelatenz risikogerecht bewerten. Zeit- und Speicherkomplexität bei wachsendem Datenbestand berücksichtigen. Budgets und Abnahmeschwellen anhand nativer Baselines und Eigentümerentscheidung festlegen, nicht erfinden.
- Daten möglichst einmal erfassen und aufbereiten; redundante Geräteabfragen, Serialisierung, Dekompression, Validierung und Speicherung vermeiden, sofern fachliche Gleichwertigkeit nachgewiesen ist. V1/V2-Konsolidierung erst nach vollständigem Schema-/Consumer-Vergleich, Integritäts-, Migrations- und Rollback-Nachweis; keine implizite Löschfreigabe.
- Inkrementelle Validierung/Aggregation, selektive Zeitbereichsabfragen, Streaming, begrenzte Batches, Queues, Caches und Parallelität bevorzugt prüfen. Keine ungebundenen Vollscans oder vollständige RAM-Materialisierung wachsender Historien. Indizes, Kompression, Caching und Parallelisierung nur bei gemessenem Gesamtnutzen einschließlich Pflege-, Speicher- und Recovery-Kosten einsetzen.
- Monitoring und sichere Lifecycle-Arbeit haben Vorrang vor optionaler Archivierung, Exporten und Hintergrundanalysen. Arbeit begrenzen, abbrechbar gestalten, Backpressure und sichere Wiederaufnahme berücksichtigen; keine Busy-Loops, Retry-Stürme oder unnötigen UI-/API-Pollingverkehr. Interne Flash-Schreibzugriffe minimieren; Mount-/Storage-Sicherheitsgrenzen erhalten.
- Performance-relevante Änderungen benötigen vergleichbare Vorher-/Nachher-Messungen am exakten Quell-/Buildstand auf der nativen OpenWrt-Referenzplattform sowie relevante Windows-Regressionsnachweise. Messumgebung, Datenumfang, Lastprofil, Messmethode, CPU/RSS/Peak/MemAvailable, I/O und relevante Latenzen dokumentieren; bei Historienänderungen Skalierung über mehrere repräsentative Bestandsgrößen prüfen. Hosted CI und synthetische Benchmarks ersetzen keine erforderliche native Qualifikation. Nicht anwendbare Messungen begründen; fehlende Pflichtnachweise als BLOCKED/NOT RUN ausweisen.
- Performance ist ein verbindliches Akzeptanzgate: relevante Regressionen vor Abschluss beheben oder ausdrücklich durch den Eigentümer mit dokumentierter Auswirkung und Begründung akzeptieren lassen. Keine Optimierung durch Abschalten notwendiger Integritäts-, Authentifizierungs-, Safety- oder Recovery-Prüfungen, stillen Datenverlust, falsche Freshness oder schwächere Messsemantik. Destruktive Tests und produktive Lasttests bleiben gesondert freigabepflichtig.

Referenzevidenz: [#61 Dauerbetrieb](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/61), [#60 Startperformance/Skalierbarkeit](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/60), [#34 Historienabfragen](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/34), [#33 Aufbewahrung/Rotation](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/33). Aufbewahrungsgrenzen erst nach nachgewiesener Verarbeitungskapazität und sicherem Archiv-/Backup-Konzept erweitern. Diese Regel autorisiert keine Implementierung, Policy-Änderung, Geräteaktion oder Release.

## Work-Path und Checkpoints

Issue-Namenskonvention und Status siehe GITHUB_HOWTO. Vor substantieller Arbeit freigegebenen Scope, erlaubte/geschützte Pfade, Validation Plan, Zielversion (sofern definiert), Work-Path-Grund, Base-main und Start-Work-Head in einem Rolling Comment dokumentieren. Work-Chat-ID sichtbar ausgeben und dort erfassen.

Checkpoint = kohärenter persistierter Quellstand, nicht zwingend releasefähig. Möglichst höchstens 10–15 Minuten substantiell abgeschlossener Arbeit nur in flüchtigem Kontext halten; zusätzlich vor langer/riskanter Sequenz. Keine rein zeitgesteuerten Git-Commits. Ein Commit pro sinnvoller Phase inklusive Checkpoint-Body; fokussierte Tests vor/as part of checkpoint, sofern ausführbar. Ein bewusst RED-Test oder noch offene Matrix ist zulässig, wenn ausdrücklich markiert. Nicht die gesamte Matrix pro Zwischencommit wiederholen. Checkpoint-Overhead möglichst gering (Lenovo-Richtwert ca. 1–2 Minuten exklusive Test-/Queuezeit).

Commit-Body: Issue, Base-main, Phase/Checkpoint, erledigt, tatsächlich ausgeführte Tests und Resultate, nicht ausgeführte Tests, offene Arbeit, Entscheidungen/Blocker, exakte nächste Aktion. Ref-Readback und Ledger aktualisieren. Checkpoint ist Persistenzgate, kein Stoppsignal; im selben Turn autorisierte Arbeit soweit möglich fortführen. Kein Versprechen über Weiterarbeit zwischen Turns.

## Test-first und Validation Ownership

Bei bestätigtem Bug/Regression fokussierten permanenten Test für erwartetes Verhalten erstellen, auf ungefixter kanonischer Basis RED aus dem richtigen fachlichen Grund nachweisen, kleinsten Fix implementieren, denselben Test GREEN. Keine absichtlich fehlerhafte Release-Candidate als RED-Test. Ist RED-Ausführung technisch nicht möglich, BLOCKED/NOT RUN dokumentieren, nicht erfinden; keine unqualifizierte Release-Freigabe.

Für Features vor Umsetzung Akzeptanzfälle, Failure-Pfade, Test-Owner und betroffene Verträge definieren. Syntax/Lint, Unit-/Contract-/Integration-/Security-/Regressionstests nach Risiko; bei IO, CLI und Tooländerungen reale nicht destruktive Smoke-Aufrufe, nicht nur Quelltextprüfung. Bei Schema/Policy/Identifier-Änderungen Contract-Propagation-Sweep (alle Produzenten/Consumer/Tests/Dokumente) und Change-Impact-Matrix (Verantwortung, geschützte Pfade, betroffene Systeme, Testnachweis). Relevante Tests nicht doppelt ohne Grund ausführen. Deterministische Generierung und saubere Diffs bei generierten Artefakten prüfen. Unerwartet große Diffs, Löschungen, Encoding-/Line-ending-Änderungen und Safety-Änderungen vor Veröffentlichung untersuchen.

Testzustände PASS / FAIL / BLOCKED / NOT RUN / N/A (mit Begründung), genaue passed/expected-Zahlen soweit verfügbar, SHA, Umgebung und Beleg. Simulation, Hosted CI und tatsächliche FRITZ!-Geräteprüfung strikt trennen.

## Development Completion

Vor releasefähiger Candidate den finalen exakten Work-SHA mit vollständigem relevanten Testumfang qualifizieren. Keine fehlenden oder veralteten Pflichtnachweise als N/A deklarieren. Bei geänderter Basis/Tree betroffene Evidenz neu ermitteln. Erst dann releasefähigen Stand nach RELEASE_PROCESS vorbereiten. FMHC-1 führt im Work-Path die ersten automatisierten Pflichtprüfungen und Release-Qualifikation ein. Aktuellen Stand und tatsächliche Ausführung direkt verifizieren. Dokumentationsänderungen benötigen nur passende Dokument-/Diff-Validierung.

## Kommunikation

Bei längerer Arbeit nach sinnvollen Meilensteinen und spätestens etwa alle 5 Minuten einen nutzerseitigen Fortschrittsstand mit tatsächlichen Ergebnissen/Blockern geben. Rolling-Comment-Heartbeat separat ca. 3 Minuten; nicht durch Chatnachrichten ersetzen. Bei Chat-Abbruch nur den letzten verifizierten persistierten Stand voraussetzen. Abschlussbericht siehe BUILD_DEPLOYMENT_REPORTING.
