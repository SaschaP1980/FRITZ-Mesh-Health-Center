# Handover – FRITZ!Mesh Health Center

Stand: 2026-12-14
Projektphase: Phase 0 (PoC) durch Eigentümer abgeschlossen; erste Monitoring-Version in Entwicklung, M01–M07 und PAL integriert; M07a und M08 geplant (Steuerungs-Epic #2).
Kanonisches Repository: [SaschaP1980/FRITZ-Mesh-Health-Center](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center), Branch main, privat.

## Bestätigter Ausgangspunkt

- Schwankende Verbindungsqualität und nach Tagen gelegentlich nur durch Neustart des betroffenen Geräts behebbare Störungen; bemerkbar insbesondere bei Streaming oder Video-Calls im OG. Ursache bislang unbewiesen.
- Keine dauerhaft verfügbaren Endgeräte an den Repeatern. Keine permanenten Mess-Clients als Systemvoraussetzung.
- Ziel: präventive Erkennung und möglichst Behebung, bevor Nutzung beeinträchtigt ist. Gezielte Neustarts im konfigurierbaren Zeitfenster oder nach Benutzerbestätigung.

| Gerät | Standort | Vorgelagertes Gerät |
|---|---|---|
| FRITZ!Box 5690 Pro | EG, Wohnzimmer | Mesh Master |
| FRITZ!Repeater 6000 | OG, Ankleidezimmer direkt darüber | 5690 Pro |
| FRITZ!Repeater 6000 | EG, Büro am gegenüberliegenden Hausende | 5690 Pro |
| FRITZ!Repeater 1200 AX | Garage | 5690 Pro |
| FRITZ!Box 7590 | Keller | Repeater 6000 Büro |

Standorte und Parent-Beziehungen sind vom Nutzer bestätigt und im CP-17-Mesh-Snapshot konsistent; Parent-Pfade sind abgeleitet. Vier WLAN-Uplinks, 5690 Pro/Repeater FRITZ!OS 8.51, 7590 8.25 laut Discovery. Der Eigentümer hat für die PoC-Discovery den Mess-Laptop per LAN am Büro-Repeater angegeben; tatsächliche Weiterleitungspfade nicht verifiziert. Die 7362 SL ist ein möglicher Monitoring-Host, nicht Teil der bestätigten aktiven Topologie.

## Aktive Arbeit / Resume-Index

- Einstieg: [docs/INITIAL_PROMPT.md](docs/INITIAL_PROMPT.md).
- Kanonisches Planungs-Epic: [#2 – erste lauffähige Monitoring-Version](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/2), offen. M01–M07 und PAL integriert und qualifiziert; aktives Implementierungs-Issue [FMHC-13 – Extended Capability Discovery](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/13) (M07a/F3), [Rolling Ledger](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/13#issuecomment-7691397178). Übrige M07a-Teilpakete/M08 nicht autorisiert.
- M07 [FMHC-10](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/10): M07 Work f283f4d0cdffc7482c023ce37bc05c62dacd4bba, Work-CI 49177730742 4/4 PASS; Eigentümer erteilt funktionale Gesamtfreigabe und Schließauftrag am 14.12.2026, ausdrücklich mit negativer Usability-Rückmeldung (keine 12/12 Einzeltestbehauptung). Merge e2eb4d79f641bb6ac0a3fbc9b3f62d44052759f4, [Merge-CI 49232812754](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/actions/runs/49232812754) 4/4 PASS, 198 s; Linux 183 / Windows 170 Go-PASS-Ausgaben inkl. Untertests, 0 FAIL, synthetische UI, MIPS-Cross-Build, 7 Packaging-Tests, Reproduzierbarkeit, 10 Notices und nativer Windows-Package-Smoke PASS. Merge-Tree 108 Blobs, nur HANDOVER/ROADMAP abweichend vom qualifizierten Work. Dashboard-Neukonzeption als Folgeanforderung in FMHC-12 Abschnitt G. Kein Release. [Rolling Ledger](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/10#issuecomment-7682287043).
- Wesentliche Folgeplanung: [FMHC-12 – M07a Health Engine 2.0](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/12) (Backlog; nur Teilpaket F3 in FMHC-13 autorisiert). Nach M07 und vor M08 vorgeschlagen: zeitbasierte Mehrfenster, geschützte Langzeitreferenz, absolute/relative Qualität, Beobachtungslebenszyklus und Handlungsempfehlungen, Retention/Aggregation, längere Dashboard-Verläufe und inkrementelle Verarbeitung. M08 qualifiziert die erweiterte Engine; Ressourcenplanung mit [FMHC-11](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/11) abstimmen. M07 funktional abgenommen; Extended Discovery in FMHC-13; stabile Alias-Zuordnung, Kanalbreiten-Downgrade-Bewertung und grundlegende Dashboard-Neukonzeption bleiben Planung.
- M06 [FMHC-9](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/9): M06 Work 024727670bfc812c956f9c0562b07a84e60a0b9e; Work-CI 49151039371 4/4 PASS; native 10/10 PASS; 20/20 exported snapshots verified (prior owner acceptance). Merge d591a5873ff440f8151c1816d839db4272cb51b5, exact [Merge-CI 49162816607](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/actions/runs/49162816607) 4/4 success, 2026-12-13T20:56:52Z–20:59:50Z (178 s); all four jobs verified. Two-parent merge, 105 blobs, only HANDOVER/ROADMAP differ from qualified work. No new runtime modifications or release; M08 calibration and real OpenWrt remain open. [Rolling Ledger](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/9#issuecomment-7678209029).
- M03 [FMHC-5](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/5), PAL [FMHC-6](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/6) und M04 [FMHC-7](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/7) gemergt, Merge-CI und native Abnahmen PASS, geschlossen. Historische Work-Refs und Ledger bleiben erhalten; native OpenWrt-Hardwarequalifikation und sicherer Credential-Backend weiterhin offen.
- M05 [FMHC-8](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/8): Work-SHA `e1f6444ae3ef0f01fc6297c88f17886978cacd8b`, [Work-CI](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/actions/runs/49138594378) 4/4 PASS; Eigentümer-Praxisabnahme 10/10 + 13/13 PASS; Merge `c8098a316248f95734f52241c6efd0df823bf4e4`, [Merge-CI 49148307654](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/actions/runs/49148307654) 4/4 PASS. Abschluss ausdrücklich autorisiert; tatsächlicher Issue-Status und Detailnachweise siehe [Rolling Ledger](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/8#issuecomment-7676463546). Kein Release/Tag/Branch-Löschen im M05-Abschluss.
- PoC: [FMHC-1](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/1), am 2026-12-13 ausdrücklich geschlossen; [terminaler Rolling Comment](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/1#issuecomment-7625100414). Historische Evidenz und offene Messgrenzen dort und im Epic.
- Qualifizierte technische Referenz: CP-17 `931c2eb90625b57356e0459b6e853106d3c4b116` auf work/FMHC-1, [exakte CI](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/actions/runs/49047624794). Work-Branch erhalten. CP-17 wurde mit dem autorisierten Merge in main integriert; kein Tag oder Release. v0.1.0 bisher PoC-Ziel, kein veröffentlichtes Release.
- M01: [FMHC-3](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/3), native 3/3 und CI 49121050084 PASS; Work-SHA 45153bf24453d9e3285c8157e6a3123de7351555 integriert in main via 4320c87bd11948c7f5115d61538376e638c35cb2, Merge-CI 49123294203 4/4 PASS, Issue geschlossen. M02 Work-SHA bdc2208a2a003a7a1623916dd839152eafd11cb3 integriert via a63fb97e041d4c0a364e0edb6ca47f0289e02f89; Work-CI 49124410812 PASS, native 3/3 PASS, Merge-CI 49125566068 4/4 PASS, Issue geschlossen. M03, PAL, M04 und M05 integriert und qualifiziert. Kein CP-18-Sammelbuild, keine automatische Fortsetzung von FMHC-1.

## Was bereits vorliegt

CP-17: private qualifizierte Windows-Portable-Pakete, Go 1.27.5, lokales Webinterface, read-only Discovery, V2-DPAPI-Inventar, gemeinsame/individuelle Credentials, Zertifikat-Pinning, direkte ICMP-/Auth-/begrenzte TCP-Tests. Reale Discovery und Digest 5/5, V2-Autoload bestätigt. Senderseitiger TCP-Test belegt, Empfänger-Goodput nicht verifiziert; Messdienste wieder deaktiviert. Details, Testnachweise und offene Nachweise siehe Epic und FMHC-1. M04 Monitoring und M05 TLS-/Trust-Diagnostik implementiert und nativ abgenommen; keine Recovery-Implementierung, kein Release.

## Nächster Schritt

Erste Monitoring-Version: primär Master-Telemetrie, ergänzende sparsame Geräte-/ICMP-Abfragen, lokale Zeitreihen/Ereignisse und nachvollziehbare Health-Bewertung im Beobachtungsmodus. M01–M08 einschließlich geplantem Zwischenschritt M07a im Epic. M05 konfigurierbares Zertifikatsvertrauen (manuell als Default, automatische Annahme als ausdrücklicher Opt-in) abgenommen. M06 und M07 abgenommen und integriert; nächster vorgeschlagener Schritt: Extended Capability Discovery aus FMHC-12 nach eigener Freigabe. Keine automatische Maßnahme. Keine regelmäßige aktive Durchsatzmessung, keine Recovery-Ausführung.

## Offene Punkte und Grenzen

Keine bestätigte Störungsursache, keine empirischen Langzeit-Baselines oder validierten Warnschwellen. Clientpfade ohne verbundene Clients nicht direkt messbar. Semantik/Aktualität der Telemetrie, Messstandort, Storage, Host, Intervalle, Zielversion und Abnahmekriterien der neuen Version im Epic konkretisieren. Bisherige Architektur-/Toolchain-Freigaben galten FMHC-1, Fortgeltung für neue Issues abstimmen. Private Eigennutzung bleibt verbindlich. V1-Migration, Batch-Zertifikatsimport, historische Topologie nach Neustart, lokaler Rohdatenexport und Empfänger-Goodput nicht ausdrücklich abgenommen; kein festgestellter Blocker für passive Überwachung.

## Einstieg für neue Chats/Agenten

Ausschließlich über INITIAL_PROMPT.md bootstrappen, Pflichtlektüre und aktuelle Issue-/Ref-/CI-Evidenz gemäß dortigem Gate rekonstruieren. Keine alte ZIP-Version oder frühere Chat-Aussage ungeprüft als aktuellen Repository-Stand übernehmen. Nächsten Auftrag gegen offene Punkte abgleichen. Reale Messdaten und Secrets lokal halten.
