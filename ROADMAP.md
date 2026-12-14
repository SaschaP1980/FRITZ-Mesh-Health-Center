# Roadmap

Stand 2026-12-14. Phase 0 als PoC durch Eigentümer abgeschlossen; Folgephasen bleiben Planung. Das [Steuerungs-Epic #2](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/2) ist die kanonische Detailplanung der ersten Monitoring-Version (M01–M08 einschließlich geplantem M07a). Übergänge anhand Evidenz und ausdrücklicher Freigabe.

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

M01–M07, PAL und M07a/F3 integriert und qualifiziert. [FMHC-13](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/13) Extended Capability Discovery abgenommen, Merge-CI PASS; Ergebnisse in [FMHC-12 Abschnitt I](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/12). FMHC-14 Device Identity & Alias Management technisch und nativ abgenommen (F1–F5: 9/9 PASS), in main integriert, Merge-CI 4/4 PASS; [FMHC-15 Extended Telemetry Collector](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/15) technisch 4/4 PASS, native Abnahme offen. [FMHC-16 History Engine 2.0](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/16) CP16 technisch 4/4 PASS, Restumfang und native Abnahme offen. Eigentümerentscheidung: [FMHC-17 Dashboard 2.0](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/17) jetzt autorisiert (Topology-first/Drilldown, Standardpause 60 s), anschließend gemeinsame native Praxisabnahme und UI/UX-Nachschärfung, dann Baseline Qualification Assistant → Health Engine 2.0 → Adaptive Diagnostics → M08 Dauerbetriebsqualifikation. Übrige Pakete nicht autorisiert.

## Geplanter Zwischenschritt M07a – Health Engine 2.0

[FMHC-12](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/12) dokumentiert die M06/M07-Praxisbefunde und den Entwurf: 20-Zyklen-Health-/Export-/Dashboard-Fenster von persistenter Retention trennen; Kurz-/Mittel-/Langzeitfenster, geschützte Langzeitreferenzen, absolute/relative Qualität und Null-MAD, verbindungsspezifische Vergleichsgrenzen, persistenter Beobachtungslebenszyklus, Schweregrade und Handlungsempfehlungen ohne Recovery-Ausführung; konfigurierbare Retention, Min/Max/Median-Aggregation, wählbare Zeiträume und inkrementelle Verarbeitung. Die Zeiträume/Grenzwerte sind Vorschläge, keine produktiven Defaults. M08 übernimmt danach reale Erkennungs-, Fehlalarm-, Dauerbetriebs- und Ressourcenqualifikation; Host-/Storage-Fragen mit [FMHC-11](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/11) abstimmen. M07-Abnahmescope bleibt unverändert. FMHC-13 wurde separat autorisiert, abgenommen und integriert. FMHC-14 und FMHC-15 separat implementiert; keine weitere Implementierungs-, Geräte- oder Release-Freigabe.

## Offene Entscheidungen

- Monitoring-Host: vorhandene FRITZ!Box 7362 SL mit OpenWrt als Kandidat, Alternativen bei unzureichenden Ressourcen.
- Konkrete Ausführungsdetails im freigegebenen Toolchain-/Packaging-/Versionsrahmen für FMHC-1; finaler Dauerbetriebs-Stack, Datenbank, Deployment und Benachrichtigungskanal für spätere Phasen.
- LAN-/WLAN-Uplinks, FRITZ!OS-Versionen, nachgewiesene Schnittstellen und tatsächliche Messgrenzen.
- Messintervalle, Baseline-Lernzeit, Schwellenwerte, Fehlerbudget und Recovery-Policy anhand realer Daten.
- Lizenz und konkrete Release-/CI-Implementierung; bei Bedarf eigener qualifizierter Recovery-Ledger-Writer und native Issue-Status-Automation (derzeit manueller Prozess).

Priorität: Präventive Erkennung und möglichst Wiederherstellung vor einer Nutzerstörung, nicht bloß eine hohe Anzahl von Messwerten oder Neustarts.


13.12.2026: M04 native 10/10 PASS; Merge und Schließung ausdrücklich autorisiert, Merge-CI vor Schließung prüfen. M05 autorisiert, siehe Epic #2.

13.12.2026: M04 [FMHC-7](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/7) gemergt (8187fbcc), exakte Merge-CI 49137547408 PASS und geschlossen. [FMHC-8 M05](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/8) autorisiert, aktiver Work-Path; M06 nicht autorisiert.

13.12.2026: M05 [FMHC-8](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/8) abgenommen und integriert (c8098a316248f95734f52241c6efd0df823bf4e4), [Merge-CI 49148307654](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/actions/runs/49148307654) 4/4 PASS. Automatische Pin-Annahme und Persistenz praktisch belegt, ursprüngliche Rückkehr zur manuellen Einstellung im Wiederholungstest nicht reproduzierbar. Keine zusätzliche Geräteprüfung, kein Release, M06 nicht autorisiert.

13.12.2026: Eigentümer hat M06 ausdrücklich zur Implementierung freigegeben. FMHC-9 Work-Path; experimentelle individuelle Referenz und Rate-/Signal-/Topologiekorrelation aus bestehender Historie, keine Recovery oder neue Geräteabfragen. Qualifikation/Abnahme nach Ledger.

14.12.2026: M06 Work 024727670bfc812c956f9c0562b07a84e60a0b9e; Work-CI 49151039371 4/4 PASS; native 10/10 PASS; 20/20 exported snapshots verified (prior owner acceptance). Merge d591a5873ff440f8151c1816d839db4272cb51b5, exact [Merge-CI 49162816607](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/actions/runs/49162816607) 4/4 success, 2026-12-13T20:56:52Z–20:59:50Z (178 s); all four jobs verified. Two-parent merge, 105 blobs, only HANDOVER/ROADMAP differ from qualified work. No new runtime modifications or release; M08 calibration and real OpenWrt remain open. M07 autorisiert, FMHC-10.

14.12.2026: M07 Work f283f4d0cdffc7482c023ce37bc05c62dacd4bba, Work-CI 49177730742 4/4 PASS; Eigentümer erteilt funktionale Gesamtfreigabe und Schließauftrag am 14.12.2026, ausdrücklich mit negativer Usability-Rückmeldung (keine 12/12 Einzeltestbehauptung). Merge e2eb4d79f641bb6ac0a3fbc9b3f62d44052759f4, [Merge-CI 49232812754](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/actions/runs/49232812754) 4/4 PASS, 198 s; Linux 183 / Windows 170 Go-PASS-Ausgaben inkl. Untertests, 0 FAIL, synthetische UI, MIPS-Cross-Build, 7 Packaging-Tests, Reproduzierbarkeit, 10 Notices und nativer Windows-Package-Smoke PASS. Merge-Tree 108 Blobs, nur HANDOVER/ROADMAP abweichend vom qualifizierten Work. Dashboard-Neukonzeption als Folgeanforderung in FMHC-12 Abschnitt G. Kein Release. Nächster vorgeschlagener Schritt ist Extended Capability Discovery, danach sichere Identität/Aliasse und Telemetrie-/History-/Baseline-Architektur; Dashboard-Neukonzeption vor produktiver Health Engine 2.0-Oberfläche. Keine Implementierungsfreigabe.

14.12.2026: FMHC-13 Extended Discovery (M07a/F3): Eigentümerabschluss am 14.12.2026 ausdrücklich autorisiert, Work 6e6f7ad50dd488e54a9cf4dfd7b2e96a63fdf5d4 / Work-CI 49246134744 4/4 PASS. Native Iteration 3: 5/5 Geräte, 7/7 ausgeführte Peer-Breitenabfragen, 188 positive unterstützte Stream-Einzelwerte, 1707 Feldinstanzen; aktive Streams/Retry/Peer-Traffic nicht qualifiziert. Merge 1b3771b1821fea182d811ccefa385506dcca26d4, [Merge-CI 49273410730](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/actions/runs/49273410730) 4/4 PASS, 193 s (11:14:47–11:18:00 UTC); Linux 194/Windows 181 Go-PASS-Ausgaben inkl. Untertests, 0 FAIL, MIPS-Cross-Build, synthetische UI, 7 Packaging-Tests, Reproduzierbarkeit, native Windows-Package-Smoke und 10 Notices PASS. Merge 115 Blobs, 19 übernommene Work-Pfade, nur HANDOVER/ROADMAP abweichend vom qualifizierten Work. Kein Release. Qualifizierte Daten und Grenzen in [FMHC-12 Abschnitt I](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/12), [Ledger](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/13#issuecomment-7691397178).

14.12.2026: FMHC-14 Work ff37af50fcb3cfcec9d6517206face5ed46ddcdb, Work-CI 49301929368 4/4 PASS, F1–F5 native 9/9 PASS und UI-Feedback bestätigt. Eigentümerabschluss ausdrücklich autorisiert. Merge `4eec2df18c6f91e9308b8505af0a33ef9743f4b1`, [Merge-CI 49309491847](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/actions/runs/49309491847) 4/4 PASS (172 s; Linux 204 / Windows 191 Go-PASS-Ausgaben inkl. Untertests, 0 FAIL, MIPS compile, synthetische UI, 7 Packaging-Tests, Reproduzierbarkeit, 10 Notices und nativer Windows-Package-Smoke PASS). 120 Blobs; nur HANDOVER/ROADMAP abweichend vom qualifizierten Work. Schließstatus siehe [FMHC-14 Ledger](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/14#issuecomment-7698101976). FMHC-15 kombinierter Work cae191362159314159ad394e836f5107b48d4444, CI 49302664686 4/4 PASS; native Abnahme separat offen. Kein Release.
