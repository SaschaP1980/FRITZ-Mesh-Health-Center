# Build & Deployment Reporting

Adaptiert aus [Lenovo Reporting Standard](https://github.com/SaschaP1980/LenovoBootSelector/blob/fe1c8d2ed65bb3a0052ab858054a9d004dbac9e8/docs/BUILD_DEPLOYMENT_REPORTING.md). Gilt für tatsächliche Builds, Releases, Deployments und deren Zwischenstände; nicht für bloße Dokumentationscommits.

Kompakter deutschsprachiger Abschlussbericht: Zielversion/Scope, verifizierter Status (PASS/FAIL/BLOCKED/PENDING), tatsächliche End-to-End-Zeit mit Start/Ende (oder unbekannt), anwendbare Gate-Ergebnisse mit passed/expected und exaktem SHA, offene Tests, relevante Findings/Fehler/Umgebungsgrenzen, Publikationsreferenzen (Issue/Ledger, PR, Commit, Tag, Assets mit Größe/SHA-256), Abnahmestatus und exakte nächste Aktion.

Wall-clock, Queue, Setup, Tests und parallele Jobs getrennt; kritischer Pfad nicht Summe paralleler Zeiten. Keine unbekannte Dauer als 0, keine simulierte Metrik als real. Modell-/Thinking-Effort-Angaben bei Benchmark nur mit Herkunft (assistant-declared, user-reported, runtime-exposed, unknown). Keine Ableitung aus Geschwindigkeit.

Automatisierte Tests, Simulation und reale FRITZ!-Geräte-/Netzwerkprüfung separat ausweisen. Benötigte Nutzerabnahme als konkrete noch offene Checkliste für exakten Issue-/Versionsstand, ggf. interaktiv mit ausdrücklicher Abschlussbestätigung; keine Häkchen vorab setzen, keine Issue-Schließung nur durch UI-Interaktion ohne verifizierte explizite Bestätigung. Teil-/Fehlabnahme präzise dokumentieren. Keine zusätzlichen Reboots oder Tests auf realer Hardware ohne Freigabe.

Technische Build-Evidenz und Timing-Details gehören dauerhaft ins Rolling Comment/Archiv oder die Release-Historie. Chatbericht ist eine Zusammenfassung, keine kanonische Quelle. Keine behaupteten Tools, Workflows, Gates, Artefakte oder Abnahmen ohne tatsächlichen Nachweis.
