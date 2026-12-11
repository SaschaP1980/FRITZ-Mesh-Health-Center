# Roadmap

Stand 2026-12-11. Phasen sind Planungsentwurf; keine Phase implementiert. Übergänge erfolgen anhand der Evidenz und nach Freigabe des jeweiligen Umfangs.

| Phase | Inhalt | Abnahmekriterium | Status |
|---|---|---|---|
| 0 | Capability Discovery | Reale gerätespezifische Capability-Matrix, Quellen und Messgrenzen; keine Konfigurationsmutation | Offen |
| 1 | Monitoring | Geräte/Topologie, Zeitreihen, aktive und verfügbare passive Messungen; fehlende Daten erkennbar | Offen |
| 2 | Health Engine | Baselines, Trends, persistente Auffälligkeiten, Topologiekorrelation; im Beobachtungsmodus validiert | Offen |
| 3 | Throughput Engine | Nur bei nachgewiesenen geeigneten Endpunkten: reproduzierbare, begrenzte lokale Messungen; sonst dokumentierter Ersatz durch Proxy-Indikatoren | Offen / bedingt |
| 4 | Manual Recovery | Zielgebundener kontrollierter Neustart nach ausdrücklicher Freigabe; Vorher-/Nachher-Evidenz und Fehlerpfade | Offen |
| 5 | Scheduled Recovery | Wartungsfenster, persistente Freigaben, Cooldowns, Schutzregeln und erneute Prüfung | Offen |
| 6 | Self-Healing | Realer Beobachtungsnachweis, vertretbare Fehlalarmrate, kontrollierte Freigabe automatischer Recovery | Offen |
| 7 | Dauerbetrieb / Deployment | Ressourcentest, Neustartfestigkeit, lokale Bedienung, Datenhaltung und Betriebsdokumentation | Offen |

## Nächster Arbeitsschritt

Vor jedem neuen Chat [INITIAL_PROMPT.md](docs/INITIAL_PROMPT.md) anwenden. Phase 0 detaillieren und ein read-only Discovery-Werkzeug entwickeln. Siehe [CAPABILITY-DISCOVERY.md](docs/CAPABILITY-DISCOVERY.md). Noch keine produktive Recovery.

## Offene Entscheidungen

- Monitoring-Host: vorhandene FRITZ!Box 7362 SL mit OpenWrt als Kandidat, Alternativen bei unzureichenden Ressourcen.
- Technologie-Stack, Datenbank, Deployment, Benutzeroberfläche, Benachrichtigungskanal.
- LAN-/WLAN-Uplinks, FRITZ!OS-Versionen, nachgewiesene Schnittstellen und tatsächliche Messgrenzen.
- Messintervalle, Baseline-Lernzeit, Schwellenwerte, Fehlerbudget und Recovery-Policy anhand realer Daten.
- Lizenz und konkrete Release-/CI-Implementierung; bei Bedarf eigener qualifizierter Recovery-Ledger-Writer und native Issue-Status-Automation (derzeit manueller Prozess).

Priorität: Präventive Erkennung und möglichst Wiederherstellung vor einer Nutzerstörung, nicht bloß eine hohe Anzahl von Messwerten oder Neustarts.
