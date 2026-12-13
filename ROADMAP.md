# Roadmap

Stand 2026-12-13. Phase 0 als PoC durch Eigentümer abgeschlossen; Folgephasen bleiben Planung. Das [Steuerungs-Epic #2](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/2) ist die kanonische Detailplanung der ersten Monitoring-Version (M01–M08). Übergänge anhand Evidenz und ausdrücklicher Freigabe.

| Phase | Inhalt | Abnahmekriterium | Status |
|---|---|---|---|
| 0 | Capability Discovery | Reale gerätespezifische Capability-Matrix, Quellen und Messgrenzen; keine Konfigurationsmutation | PoC abgeschlossen: [FMHC-1](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/1) |
| 1 | Monitoring | Primär Master-Telemetrie, ergänzende leichte Probes, Zeitreihen und Ereignisse; fehlende Daten erkennbar | Planung: Epic #2 |
| 2 | Health Engine | Baselines, Trends, persistente Auffälligkeiten, Topologiekorrelation; im Beobachtungsmodus validiert | Planung: Epic #2 |
| 3 | Throughput Engine | Nur bei nachgewiesenen geeigneten Endpunkten: reproduzierbare, begrenzte lokale Messungen; sonst dokumentierter Ersatz durch Proxy-Indikatoren | Nachrangig / optional, kein Gate der ersten Monitoring-Version |
| 4 | Manual Recovery | Zielgebundener kontrollierter Neustart nach ausdrücklicher Freigabe; Vorher-/Nachher-Evidenz und Fehlerpfade | Offen |
| 5 | Scheduled Recovery | Wartungsfenster, persistente Freigaben, Cooldowns, Schutzregeln und erneute Prüfung | Offen |
| 6 | Self-Healing | Realer Beobachtungsnachweis, vertretbare Fehlalarmrate, kontrollierte Freigabe automatischer Recovery | Offen |
| 7 | Dauerbetrieb / Deployment | Ressourcentest, Neustartfestigkeit, lokale Bedienung, Datenhaltung und Betriebsdokumentation | Offen |

## Nächster Arbeitsschritt

M03 [FMHC-5](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/5) und PAL [FMHC-6](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/6) integriert, Merge-CI und native Abnahme PASS, geschlossen. Aktives M04-Issue [FMHC-7](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/7) aus Epic #2, dessen Ledger bestimmt den nächsten verifizierten Arbeitsschritt. M05 nicht autorisiert.

## Offene Entscheidungen

- Monitoring-Host: vorhandene FRITZ!Box 7362 SL mit OpenWrt als Kandidat, Alternativen bei unzureichenden Ressourcen.
- Konkrete Ausführungsdetails im freigegebenen Toolchain-/Packaging-/Versionsrahmen für FMHC-1; finaler Dauerbetriebs-Stack, Datenbank, Deployment und Benachrichtigungskanal für spätere Phasen.
- LAN-/WLAN-Uplinks, FRITZ!OS-Versionen, nachgewiesene Schnittstellen und tatsächliche Messgrenzen.
- Messintervalle, Baseline-Lernzeit, Schwellenwerte, Fehlerbudget und Recovery-Policy anhand realer Daten.
- Lizenz und konkrete Release-/CI-Implementierung; bei Bedarf eigener qualifizierter Recovery-Ledger-Writer und native Issue-Status-Automation (derzeit manueller Prozess).

Priorität: Präventive Erkennung und möglichst Wiederherstellung vor einer Nutzerstörung, nicht bloß eine hohe Anzahl von Messwerten oder Neustarts.


13.12.2026: M04 native 10/10 PASS; Merge und Schließung ausdrücklich autorisiert, Merge-CI vor Schließung prüfen. M05 autorisiert, siehe Epic #2.

13.12.2026: M04 [FMHC-7](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/7) gemergt (8187fbcc), exakte Merge-CI 49137547408 PASS und geschlossen. [FMHC-8 M05](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/8) autorisiert, aktiver Work-Path; M06 nicht autorisiert.
