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

Vor jedem neuen Chat [INITIAL_PROMPT.md](docs/INITIAL_PROMPT.md) anwenden. FMHC-1 ist geschlossen, CP-17 qualifiziert auf work/FMHC-1 und mit diesem Merge in main integriert. M01 abgeschlossen und integriert (Merge 4320c87bd11948c7f5115d61538376e638c35cb2). M02 [FMHC-4](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/4) abgeschlossen und integriert (Merge a63fb97e041d4c0a364e0edb6ca47f0289e02f89, CI und native PASS). Aktives M03-Issue [FMHC-5](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/5) aus [Epic #2](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/2); native Persistenz-/Export-Evidenz PASS, Abschlussfreigabe ausstehend. [FMHC-6 – PAL](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/6) vor M04 ausdrücklich autorisiert, abhängiger Work-Branch ab qualifiziertem M03. Plattformprovider, Pfade, Lifecycle, Linux-ICMP und MIPS-Cross-Build; OpenWrt-Schlüsselbackend, LAN-Sicherheit, Dienstintegration und native Hardwarequalifikation separat. Die beiden Ledger bestimmen die nächsten verifizierten Schritte; M03 zuerst integrieren, keine implizite Schließfreigabe. Ziel: Überwachung, Protokollierung/Historie und Bewertung im Beobachtungsmodus; Recovery später separat freigeben. Die Detailentscheidungen für FMHC-1 bleiben historisch dokumentiert; Folgefreigaben, Zielversion und Dauerbetriebs-Stack im Epic klären.

## Offene Entscheidungen

- Monitoring-Host: vorhandene FRITZ!Box 7362 SL mit OpenWrt als Kandidat, Alternativen bei unzureichenden Ressourcen.
- Konkrete Ausführungsdetails im freigegebenen Toolchain-/Packaging-/Versionsrahmen für FMHC-1; finaler Dauerbetriebs-Stack, Datenbank, Deployment und Benachrichtigungskanal für spätere Phasen.
- LAN-/WLAN-Uplinks, FRITZ!OS-Versionen, nachgewiesene Schnittstellen und tatsächliche Messgrenzen.
- Messintervalle, Baseline-Lernzeit, Schwellenwerte, Fehlerbudget und Recovery-Policy anhand realer Daten.
- Lizenz und konkrete Release-/CI-Implementierung; bei Bedarf eigener qualifizierter Recovery-Ledger-Writer und native Issue-Status-Automation (derzeit manueller Prozess).

Priorität: Präventive Erkennung und möglichst Wiederherstellung vor einer Nutzerstörung, nicht bloß eine hohe Anzahl von Messwerten oder Neustarts.
