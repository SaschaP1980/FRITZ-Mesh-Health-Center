# Roadmap

Stand 2026-12-18. Phase 0 als PoC abgeschlossen, Monitoring-Bestand technisch und nativ qualifiziert; weitere Phasen/Erweiterungen bleiben offen. Das [Steuerungs-Epic #2](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/2) ist die kanonische Detailplanung der ersten Monitoring-Version (M01–M08 einschließlich geplantem M07a). Übergänge anhand Evidenz und ausdrücklicher Freigabe.

| Phase | Inhalt | Abnahmekriterium | Status |
|---|---|---|---|
| 0 | Capability Discovery | Reale gerätespezifische Capability-Matrix, Quellen und Messgrenzen; keine Konfigurationsmutation | PoC abgeschlossen: [FMHC-1](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/1) |
| 1 | Monitoring | Primär Master-Telemetrie, ergänzende leichte Probes, Zeitreihen und Ereignisse; fehlende Daten erkennbar | Implementierter Bestand integriert; Gesamt-DoD/M08 offen: Epic #2 |
| 2 | Health Engine | Baselines, Trends, persistente Auffälligkeiten, Topologiekorrelation; im Beobachtungsmodus validiert | M06 Beobachtung implementiert; Health Engine 2.0 offen: #12 |
| 3 | Throughput Engine | Nur bei nachgewiesenen geeigneten Endpunkten: reproduzierbare, begrenzte lokale Messungen; sonst dokumentierter Ersatz durch Proxy-Indikatoren | Nachrangig / optional, kein Gate der ersten Monitoring-Version |
| 4 | Manual Recovery | Zielgebundener kontrollierter Neustart nach ausdrücklicher Freigabe; Vorher-/Nachher-Evidenz und Fehlerpfade | Kontrollierter Einzelclient-Reconnect #21 integriert; Enhancement #44 (Regression, vollständige WLAN-Client-Abdeckung und Netzwerkgeräteliste) zur Umsetzung freigegeben, Ziel 0.2.0; Router-/Repeater-Neustart separat offen |
| 5 | Scheduled Recovery | Wartungsfenster, persistente Freigaben, Cooldowns, Schutzregeln und erneute Prüfung | Offen |
| 6 | Self-Healing | Realer Beobachtungsnachweis, vertretbare Fehlalarmrate, kontrollierte Freigabe automatischer Recovery | Offen |
| 7 | Dauerbetrieb / Deployment | Ressourcentest, Neustartfestigkeit, lokale Bedienung, Datenhaltung und Betriebsdokumentation | Offen |

## Aktueller Entwicklungsstand

[FMHC-44](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/44) ist nach Abschluss von FMHC-42 zur Implementierung autorisiert: vollständige sichere WLAN-Endgeräte-Reconnect-Abdeckung im Monitoring, unmittelbarer Folgezyklus und Netzwerkgeräteliste unter der Mesh-Übersicht. Zielversion 0.2.0; CP-/Qualifikationsstatus im Issue-Ledger, kein Release.

M01–M07, PAL, #13/#14 und die implementierten Teilstände #15 Collector, #16 History, #17 Dashboard 2.0 und #21 Controlled Client Reconnect sind gemeinsam qualifiziert in main integriert. [FMHC-26](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/26) bündelt den Abschluss: Produktcommit `6afa323b09718abc60669cebf9dd787bf9ee5124`, [Main-CI 49977148702](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/actions/runs/49977148702) 4/4 PASS, native Bestandsabnahme 6/6 PASS; 16/16 Work-Branches integriert, keine neue Produktversion oder Release. Aktuelle Issue-Schließzustände im Abschluss-Ledger; #2 bleibt bis zur Gesamtannahme offen.

FMHC-27 Q7.3: [PR #38](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/pull/38) integriert, Produktcommit `45964827dfdebd45067815e01676eacac85b4036`, [Main-CI 49985858848](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/actions/runs/49985858848) 4/4 PASS; native Eigentümerabnahme 5/5 Mesh-Geräte ohne vorherige Gesamtauthentifizierung bei bereits aktivierter automatischer Trust-Policy. Work-Branch-Löschung bestätigt. Keine Quellenpromotion; tatsächliche Rotation nicht nachgewiesen. [FMHC-27 Ledger](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/27#issuecomment-7795994032). #28 und #29 nachfolgend separat abgeschlossen.

[FMHC-28 DATA-07](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/28): diagnostische Q7-Projektion regulärer Uplinks, native Eigentümerabnahme 17.12.2026 mit ausdrücklich akzeptiertem negativem Quellenqualifikationsergebnis. 3/3 Q7-Läufe, 12/12 Breitenvergleiche und 4/4 Mesh-Master-GUI-Vergleiche stimmen überein; ein reproduzierbarer Rollenkonflikt, unabhängige lokale Stationsbindung, Hersteller-Messfrische und natürliche Breitenänderung nicht nachgewiesen. 0/4 neue Quellenautorität, keine Promotion, kein zusätzlicher Gerätezugriff oder Monitoring-/History-/Health-/Recovery-Wechsel. [PR #39](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/pull/39) integriert, Produktcommit `96796d0bb848985f2559ee51852987f6454f4e22`, [Main-CI 50002597784](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/actions/runs/50002597784) 4/4 PASS, Work-Branch automatisch gelöscht und rückgeprüft. [Abschluss-Ledger](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/28#issuecomment-7796726094). Keine neue Produktversion oder Release. #29 nachfolgend separat abgeschlossen.

[FMHC-29 DATA-07](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/29): Q7-only MLD-Forschung mit expliziter nativer Eigentümerabnahme 17.12.2026 des negativen Quellenqualifikationsergebnisses. 2/2 CP4-Q7-Läufe, 6/6 neue und 15/15 kumulative MLD-Breitenvergleiche, 3/3 zeitversetzte Mesh-Master-GUI-Vergleiche stimmen überein. MAC-Multiplizität und Affiliation im Master-Snapshot belegt; unabhängige lokale MLD-Linkidentität, Hersteller-Messfrische, Schema-9.5-Vertrag, natürliche Breitenänderung und is_upstream-Semantik nicht nachgewiesen; reproduzierbarer 5-GHz-Rollenkonflikt im Büro, kein Störungsnachweis. 0/3 neue Quellenautorität, keine Promotion, keine Zusammenlegung der Kanalbreiten, vier produktive Sollkriterien und beide PHY-Richtungen unverändert. CP5.3 MLO-Semantik bleibt ungeklärt; spätere Semantikänderung nur mit neuer ausdrücklicher Freigabe und unabhängiger Evidenz. [PR #40](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/pull/40) integriert; Produktcommit `92add448224cffa7150be71505d54075b0e5bcde`, [Main-CI 50013817551](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/actions/runs/50013817551) 4/4 PASS, Work-Branch automatisch gelöscht und rückgeprüft. [Abschluss-Ledger](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/29#issuecomment-7799074842). Keine neue Produktversion oder Release.

[FMHC-24](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/24): Live-Endgeräteaufnahme/-entfernung und Sollwertverwaltung, sichere Zyklusgrenze, revisionsgebundene atomare Speicherung und überarbeitete Dialoge UX-01–14. CP15 `7a59312612de616b45543ab610830640613f6464`, vom Eigentümer nativ akzeptiert. [PR #43](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/pull/43) integriert; Produktcommit `f9b2bae084f4218301312e343d97de9f6c0814e2`, [Main-CI 50056676586](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/actions/runs/50056676586) 4/4 PASS; Work-Branch automatisch gelöscht und rückgeprüft. [Abschluss-Ledger](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/24#issuecomment-7801711090). Version 0.1.0 unverändert, kein Release. Horizontale Mesh-Übersicht anschließend separat [FMHC-42](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/42) umgesetzt und abgenommen.

[FMHC-42](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/42): horizontale Mesh-Übersicht CP1–CP16, kompakte Verbindungen, nur qualifizierte vorwärtsgerichtete PHY-Summe, ruhige Abrufanzeige, eine gemeinsame sechs Zustände umfassende Legende und reduzierte Routinehinweise; historische und Reconnect-Pausenhinweise bleiben sichtbar. CP16 `16cdb6adc1eb9fc9bae51ad865124d4ab50668ac` nativ vom Eigentümer am 18.12.2026 abgenommen. [PR #45](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/pull/45) integriert; Produktcommit `d0ed36e6d4dd16c9058fe31e0b397a16e765552f`, [Main-CI 50251538337](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/actions/runs/50251538337) 4/4 PASS; Work-Branch automatisch gelöscht und rückgeprüft. [Abschluss-Ledger](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/42#issuecomment-7806798379). Keine Backend-/Reconnect-/Bewertungsänderung, Version 0.1.0 unverändert, kein Release. #44 danach separat.

## Nächster Arbeitsschritt

Nächste Priorität nach FMHC-42: [FMHC-44](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/44), zunächst lesende Auswertung. Keine automatische Implementierung. Nächsten Scope ausdrücklich freigeben, von aktuellem main starten. Regulär einen Work-Path qualifizieren, integrieren und abschließen, bevor abhängige Arbeit begonnen wird; Ausnahmen nur auf ausdrückliche Eigentümerentscheidung. Die Restanforderungen wurden getrennt:

| Thema | Zuständiges Folge-Issue |
|---|---|
| Baseline, Health Engine 2.0, Handlungsempfehlungen, weitere Adaptive Diagnostics | [#12](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/12) |
| Geräteklassifikation/Icons, Signal-Sollwerte | [#30](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/30), [#31](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/31) |
| P1 Aktivitäts-/Richtungs-/Freshness-Evidenz, Signalquellen-Korrelation | [#32](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/32), [#23](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/23) |
| Retention/Archivrotation, Bereichsexporte/Live-Abfragen, Backup/Restore | [#33](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/33), [#34](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/34), [#35](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/35) |
| Service-Caching/Kadenz, kontrollierte Parallelisierung | [#36](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/36), [#25](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/25) |
| Historischer Reconnect-Verlauf | [#37](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/37) |
| Benutzerführung und Kennzahlfarben, verbleibende Punkte | [#22](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/22) |
| WLAN-Endgeräte-Reconnect: Vorprüfungsfehler und vollständige Abdeckung (nächste Priorität) | [#44](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/44) |
| Host-/Ressourcenqualifikation und M08 | [#11](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/11), [#2](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/2) |
| Eigenständige spätere Recovery-/Benachrichtigungsvorhaben | [#18](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/18), [#19](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/19) |

## Geplanter Zwischenschritt M07a – Health Engine 2.0

[FMHC-12](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/12) dokumentiert die M06/M07-Praxisbefunde und den Entwurf: 20-Zyklen-Health-/Export-/Dashboard-Fenster von persistenter Retention trennen; Kurz-/Mittel-/Langzeitfenster, geschützte Langzeitreferenzen, absolute/relative Qualität und Null-MAD, verbindungsspezifische Vergleichsgrenzen, persistenter Beobachtungslebenszyklus, Schweregrade und Handlungsempfehlungen ohne Recovery-Ausführung; konfigurierbare Retention, Min/Max/Median-Aggregation, wählbare Zeiträume und inkrementelle Verarbeitung. Die Zeiträume/Grenzwerte sind Vorschläge, keine produktiven Defaults. M08 übernimmt danach reale Erkennungs-, Fehlalarm-, Dauerbetriebs- und Ressourcenqualifikation; Host-/Storage-Fragen mit [FMHC-11](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/11) abstimmen. M07-Abnahmescope bleibt unverändert. FMHC-13 wurde separat autorisiert, abgenommen und integriert. FMHC-14 und der implementierte Bestand FMHC-15/16/17/21 integriert; darüber hinausgehende Anforderungen liegen in den genannten Folge-Issues. Keine weitere Feature-, Geräte- oder Release-Freigabe.

## Offene Entscheidungen

- Monitoring-Host: vorhandene FRITZ!Box 7362 SL mit OpenWrt als Kandidat, Alternativen bei unzureichenden Ressourcen.
- Konkrete Ausführungsdetails im freigegebenen Toolchain-/Packaging-/Versionsrahmen für FMHC-1; finaler Dauerbetriebs-Stack, Datenbank, Deployment und Benachrichtigungskanal für spätere Phasen.
- LAN-/WLAN-Uplinks, FRITZ!OS-Versionen, nachgewiesene Schnittstellen und tatsächliche Messgrenzen.
- Messintervalle, Baseline-Lernzeit, Schwellenwerte, Fehlerbudget und Recovery-Policy anhand realer Daten.
- Lizenz und konkrete Release-/CI-Implementierung; bei Bedarf eigener qualifizierter Recovery-Ledger-Writer und native Issue-Status-Automation (derzeit manueller Prozess).

Priorität: Präventive Erkennung und möglichst Wiederherstellung vor einer Nutzerstörung, nicht bloß eine hohe Anzahl von Messwerten oder Neustarts.


## Historische Referenzen

Historische Detailnachweise und frühere Planungsstände bleiben unverändert in Git/Issues erhalten: [HANDOVER vor Abschluss](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/blob/6afa323b09718abc60669cebf9dd787bf9ee5124/HANDOVER.md), [ROADMAP vor Abschluss](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/blob/6afa323b09718abc60669cebf9dd787bf9ee5124/ROADMAP.md), [Steuerungs-Epic #2](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/2).
