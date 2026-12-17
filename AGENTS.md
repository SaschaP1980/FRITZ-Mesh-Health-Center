# Entwicklungsregeln für FRITZ!Mesh Health Center

Geltungsbereich: gesamtes Repository. Initiale Arbeitsregeln vom 2026-12-11; vom Projektziel abgeleitete Sicherheitsregeln und vorgeschlagene Engineering-Konventionen. Der Projektverantwortliche kann diese ausdrücklich ändern.

## Verbindlicher Session-Einstieg

[docs/INITIAL_PROMPT.md](docs/INITIAL_PROMPT.md) ist der einzige Bootstrap-Einstieg. Vor Arbeit das dortige Gate erfüllen. [Development Guidelines](docs/DEVELOPMENT_GUIDELINES.md), [GitHub How-To](docs/GITHUB_HOWTO.md), [Release Process](docs/RELEASE_PROCESS.md) und [Rolling-Comment-Template](docs/templates/WORK_PATH_ROLLING_COMMENT.md) sind die zugehörigen Prozessverträge. Keine alte Chat-Historie als Voraussetzung; laufenden Issue-Stand im kanonischen Rolling Comment und Work-Branch halten. Die Safety-Regeln unten bleiben vorrangige Produktgrenzen.

## Arbeitsweise

- Vor Änderungen README, HANDOVER, REQUIREMENTS, ROADMAP und relevante Architektur-/Diagnosedokumente lesen; tatsächlichen Git-Stand prüfen.
- Bestätigte Fakten, Hypothesen, Vorschläge und offene Entscheidungen getrennt dokumentieren. Keine Fähigkeiten, Tests, Messwerte oder Release-Ergebnisse erfinden.
- Nur freigegebenen Umfang bearbeiten. Keine eigenmächtige Erweiterung um produktive Recovery, Änderungen der Netzwerkkonfiguration oder Hardware-/Stack-Festlegungen.
- Git ist die kanonische Entwicklungsbasis. Bestehende Nutzeränderungen erhalten; keine History-Rewrites oder Force-Pushes ohne ausdrückliche Freigabe.
- Zusammengehörige Änderungen nachvollziehbar committen; vor Abschluss Diff, Tests und Dokumentationskonsistenz prüfen. Änderungen, Blocker und nicht durchgeführte Tests offen berichten.
- Bei Fehlerkorrekturen möglichst zuerst reproduzierbaren Regressionstest erstellen; fehlgeschlagene oder übersprungene Tests nicht als bestanden zählen. Für jede freigegebene Release-Version Versionsstand, Build-/Testnachweis und reproduzierbare Artefakte dokumentieren.
- Bei längeren Arbeiten sinnvolle Zwischenstände kommunizieren. HANDOVER und CHANGELOG bei relevanten Änderungen aktualisieren; offene Punkte nicht als erledigt darstellen.

## Verbindlicher Integrations- und Abschlussprozess (17.12.2026)

Für sämtliche ausführbaren Entwicklungsänderungen gilt der PR-basierte Ablauf aus [INITIAL_PROMPT](docs/INITIAL_PROMPT.md), [Development Guidelines](docs/DEVELOPMENT_GUIDELINES.md) und [GitHub How-To](docs/GITHUB_HOWTO.md): aktuelles main → Work-Branch → technische Qualifikation → erforderliche native Abnahme → kontrollierter Pull-Request-Merge → verifizierte automatische Löschung des integrierten Head-Branches → exakte Main-CI PASS → Issue-Schließung. Direkte main-Ref-Updates für Entwicklungsintegration sind unzulässig; reine Documentation-only-Änderungen bleiben nach den dortigen engen Kriterien ausgenommen. Bei fehlender Evidenz oder nicht erfolgter Branch-Löschung Issue offen halten. Keine Safety-, Geräte-, Release- oder sonstige Löschfreigabe daraus ableiten.

## Sicherheitsinvarianten

- Phase 0 ausschließlich read-only im Sinne der Gerätekonfiguration: keine Reboots, keine Schreib-/Set-Actions, keine Aktivierung von Diensten, keine Firmware- oder WLAN-Änderungen. Verifizierte Leseaufrufe und begrenzte, nicht konfigurationsändernde Messungen sind erlaubt; Lasttests erst nach gesonderter Freigabe.
- Spätere Recovery standardmäßig deaktiviert. Explizite Aktivierung und freigegebene Policy erforderlich. Kein automatischer Neustart des Mesh Masters als Default; gesonderte Freigabe erforderlich.
- Unbekannte, veraltete oder widersprüchliche Daten sind keine Neustartberechtigung. Zielidentität, aktuelle Topologie und Störung unmittelbar vorher erneut prüfen; bei Unsicherheit abbrechen.
- Nur ein Recovery-Vorgang gleichzeitig; Cooldown, Wiederholungsgrenze und Wartungsfenster/Benutzerfreigabe erzwingen. Keine blinden Retry-Schleifen bei unklarem Ausgang.
- Vorherige Evidenz sichern, abhängige Geräte berücksichtigen, danach Erreichbarkeit, Mesh-Integration und messbare Qualitätsverbesserung getrennt prüfen. Keine Verbesserung behaupten, wenn geeignete Messwerte fehlen.
- Keine Passwörter, Tokens, Session-IDs, privaten IP-/MAC-Listen, Rohlogs oder Supportdaten in Git. Synthetische oder wirksam anonymisierte Testdaten verwenden; vor Commit Inhalt zusätzlich prüfen. .gitignore allein ist kein Geheimnisschutz.
- Keine zusätzlichen permanenten Mess-Clients an Access Points voraussetzen. Fehlende Messbarkeit transparent ausweisen.

## Diagnose und Datenqualität

Strukturierte Ereignisse mit Zeitstempel, stabiler pseudonymisierter Geräte-/Pfadkennung, Datenquelle, Zustand, Entscheidung und Begründung; keine Secrets. Bei künftigen Datenmigrationen Start/Ende, geprüfte, geänderte, übersprungene, ungelöste und fehlerhafte Datensätze sowie betroffene Schema-/Storage-Bereiche dokumentieren. Telemetriequalität und Alter mitführen. Fehlend ist nicht null oder gesund.
