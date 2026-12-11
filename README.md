# FRITZ!Mesh Health Center

Autonomous FRITZ!Mesh monitoring, proactive detection of network performance degradation, topology-aware diagnostics, and controlled self-healing through targeted device recovery. Designed for continuous local operation without dedicated measurement clients at access points.

## Projektziel

Schleichende Verschlechterungen im Heimnetz erkennen und nach Möglichkeit beheben, bevor sie beim Streaming oder bei Videoanrufen auffallen. Ein erreichbarer Access Point ist nicht zwangsläufig leistungsfähig.

Das System soll kontinuierlich lokal arbeiten, die vorhandenen FRITZ!-Geräte selbst überwachen und gezielte Neustarts ausschließlich nach einer definierten Recovery-Policy auslösen (Wartungsfenster oder Benutzerfreigabe). Zusätzliche dauerhaft verfügbare Mess-Clients hinter den Access Points sind keine Voraussetzung.

## Status

**Phase 0 – Capability Discovery (Planung, [FMHC-1](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/1)).** Go, lokales Webinterface und eigenständige Neuentwicklung sind für FMHC-1 freigegeben. Bestätigter technischer Rahmen: Go 1.27.5, Windows x64, portable EXE ohne separate Sprachruntime, SemVer (Ziel v0.1.0), modulare Struktur, GitHub Actions und reproduzierbare ZIP-Artefakte mit SHA-256. Implementierung noch nicht freigegeben. Es existiert noch keine ausführbare Anwendung. Unterstützte Schnittstellen, Messwerte, Durchsatzendpunkte und Neustartfähigkeit müssen an den realen Geräten nachgewiesen werden. Keine automatische Recovery aktiviert.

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

Ein zentraler, dauerhaft erreichbarer Monitoring-Host ist vorgesehen; seine Hardware und der endgültige Technologie-Stack für den Dauerbetrieb sind noch nicht beschlossen. Keine Zugangsdaten, unbereinigten Supportdaten, privaten Gerätekennungen oder realen Messdaten in Git speichern. Das Repository ist privat; eine Lizenzentscheidung steht aus.

Herstellerreferenz: [FRITZ! Interfaces](https://fritz.com/en/pages/interfaces).
