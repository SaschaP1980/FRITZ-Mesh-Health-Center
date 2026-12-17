# Handover – FRITZ!Mesh Health Center

Stand: 2026-12-17
Projektphase: erste Monitoring-Version in Entwicklung; M01–M07, PAL und bisherige M07a-Teilstände sowie manueller Client-Reconnect qualifiziert in main integriert. M08 und Health Engine 2.0 offen.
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

## Aktueller Stand / Resume-Index

- Einstieg: [docs/INITIAL_PROMPT.md](docs/INITIAL_PROMPT.md). Aktuellen main-SHA und tatsächliche Issue-/CI-Zustände beim Bootstrap prüfen.
- Konsolidierung: [FMHC-26](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/26), [Abschluss-Ledger](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/26#issuecomment-7794712891). Qualifizierter **Produktstand** `6afa323b09718abc60669cebf9dd787bf9ee5124`, [Main-CI 49977148702](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/actions/runs/49977148702) 4/4 PASS; native Eigentümer-Bestandsabnahme A–F 6/6 PASS, 16/16 Work-Refs vollständig integriert. Version 0.1.0, kein veröffentlichtes Release. Dieser nachgelagerte Indexcommit verändert keine Produktdatei oder Paketinputs. Tatsächlicher Abschlussstatus der Issues per GitHub, nicht aus alten Ledger-Revisionen ableiten.
- M01–M07, PAL und [FMHC-13](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/13)/[FMHC-14](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/14) zuvor integriert und abgenommen (FMHC-14 9/9 PASS; [Merge-CI 49309491847](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/actions/runs/49309491847)).
- [FMHC-15 Collector](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/15): P0, selektive Peer-Abfragen, Opt-in/Opt-out, begrenzte Quellenautorität; F1 im Bestand durch gemeinsame UI-Abnahme bestätigt. [Terminales Ledger](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/15#issuecomment-7698849645).
- [FMHC-16 History](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/16): V1/V2/Archiv, staged Retention, Offline-Backup und isolierter Restore; native echte Daten 1022 Dateien/22868047 Bytes jeweils PASS. [Terminales Ledger](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/16#issuecomment-7702688904).
- [FMHC-17 Dashboard 2.0](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/17): Q7.2, Topology First, Drilldown, 60-s-Standardpause, manuelle Sollwerte, AD01/AD02, Snapshot-/Zoom-/UX-Verträge. Q7.2 14/14 diagnostische Kandidaten, 7/14 qualifizierte Seiten; keine neue Quellenautorität. [Terminales Ledger](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/17#issuecomment-7708286615).
- [FMHC-21 Controlled Client Reconnect](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/21): CP12 im nachgewiesenen Geräte-/Funktionsumfang; historische Sollabweichungsdauer, ausdrückliche Einzelaktion. Kein allgemeiner Firmware-/MLO-Nachweis, keine automatische Recovery. [Terminales Ledger](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/21#issuecomment-7749200433).
- [FMHC-27 Q7.3](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/27): begrenzte Trust-Vorbereitung für zuvor gepinnte, gespeicherte HTTPS-Ziele bei vorhandener ausdrücklich aktivierter Automatikpolicy. Native Q7-Abnahme 5/5 Geräte, 14/14 diagnostische Linkseiten ohne vorausgehende Gesamtauthentifizierung; keine neue Quellenautorität. Eigentümerfreigabe 17.12.2026. [PR #38](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/pull/38) integriert; Produktcommit `45964827dfdebd45067815e01676eacac85b4036`, [Main-CI 49985858848](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/actions/runs/49985858848) 4/4 PASS, Work-Branch automatisch gelöscht und rückgeprüft. Tatsächliche Zertifikatsrotation und ursprüngliche Q7.2-Fehlerursache unbewiesen. [Abschluss-Ledger](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/27#issuecomment-7795994032). Keine neue Produktversion oder Release. Dieser nachgelagerte Indexcommit verändert keine Produktdatei oder Paketinputs.
- [FMHC-28 DATA-07](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/28): diagnostische Q7-Projektion regulärer Uplinks, native Eigentümerabnahme 17.12.2026 mit ausdrücklich akzeptiertem negativem Quellenqualifikationsergebnis. 3/3 Q7-Läufe, 12/12 Breitenvergleiche und 4/4 Mesh-Master-GUI-Vergleiche stimmen überein; ein reproduzierbarer Rollenkonflikt, unabhängige lokale Stationsbindung, Hersteller-Messfrische und natürliche Breitenänderung nicht nachgewiesen. 0/4 neue Quellenautorität, keine Promotion, kein zusätzlicher Gerätezugriff oder Monitoring-/History-/Health-/Recovery-Wechsel. [PR #39](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/pull/39) integriert, Produktcommit `96796d0bb848985f2559ee51852987f6454f4e22`, [Main-CI 50002597784](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/actions/runs/50002597784) 4/4 PASS, Work-Branch automatisch gelöscht und rückgeprüft. [Abschluss-Ledger](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/28#issuecomment-7796726094). Keine neue Produktversion oder Release. #29 nachfolgend separat abgeschlossen. Dieser nachgelagerte Indexcommit verändert keine Produktdatei oder Paketinputs.
- [FMHC-29 DATA-07](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/29): Q7-only MLD-Forschung mit expliziter nativer Eigentümerabnahme 17.12.2026 des negativen Quellenqualifikationsergebnisses. 2/2 CP4-Q7-Läufe, 6/6 neue und 15/15 kumulative MLD-Breitenvergleiche, 3/3 zeitversetzte Mesh-Master-GUI-Vergleiche stimmen überein. MAC-Multiplizität und Affiliation im Master-Snapshot belegt; unabhängige lokale MLD-Linkidentität, Hersteller-Messfrische, Schema-9.5-Vertrag, natürliche Breitenänderung und is_upstream-Semantik nicht nachgewiesen; reproduzierbarer 5-GHz-Rollenkonflikt im Büro, kein Störungsnachweis. 0/3 neue Quellenautorität, keine Promotion, keine Zusammenlegung der Kanalbreiten, vier produktive Sollkriterien und beide PHY-Richtungen unverändert. CP5.3 MLO-Semantik bleibt ungeklärt; spätere Semantikänderung nur mit neuer ausdrücklicher Freigabe und unabhängiger Evidenz. [PR #40](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/pull/40) integriert; Produktcommit `92add448224cffa7150be71505d54075b0e5bcde`, [Main-CI 50013817551](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/actions/runs/50013817551) 4/4 PASS, Work-Branch automatisch gelöscht und rückgeprüft. [Abschluss-Ledger](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/29#issuecomment-7799074842). Keine neue Produktversion oder Release. Dieser nachgelagerte Indexcommit verändert keine Produktdatei oder Paketinputs.
- Kein neuer Feature-Work-Path durch den Abschluss autorisiert. Neue Arbeit vom tatsächlichen aktuellen main nach ausdrücklicher Freigabe; regulär erst laufendes Issue qualifizieren, integrieren und abschließen, bevor ein abhängiger Work-Path begonnen wird. Abweichung nur nach ausdrücklicher Eigentümerentscheidung. Seit 17.12.2026 verbindlicher PR-Abschlussprozess gemäß INITIAL_PROMPT/Development Guidelines/GitHub How-To: Work-Branch von aktuellem main → Qualifikation → erforderliche native Abnahme → PR-Merge → verifizierte automatische Head-Branch-Löschung → exakte Main-CI PASS → Issue schließen. Keine direkte Entwicklungsintegration nach main. Reine Documentation-only-Ausnahme bleibt bestehen.

## Offener Restumfang (Backlog, keine Implementierungsfreigabe)

| Thema | Zuständiges Folge-Issue |
|---|---|
| Baseline, Health Engine 2.0, Handlungsempfehlungen, weitere Adaptive Diagnostics | [#12](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/12) |
| Geräteklassifikation/Icons, Signal-Sollwerte | [#30](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/30), [#31](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/31) |
| P1 Aktivitäts-/Richtungs-/Freshness-Evidenz, Signalquellen-Korrelation | [#32](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/32), [#23](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/23) |
| Retention/Archivrotation, Bereichsexporte/Live-Abfragen, Backup/Restore | [#33](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/33), [#34](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/34), [#35](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/35) |
| Service-Caching/Kadenz, kontrollierte Parallelisierung | [#36](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/36), [#25](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/25) |
| Historischer Reconnect-Verlauf | [#37](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/37) |
| Benutzerführung, direkte Endgeräte-/Sollwertverwaltung | [#22](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/22), [#24](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/24) |
| Host-/Ressourcenqualifikation und M08 | [#11](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/11), [#2](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/2) |
| Eigenständige spätere Recovery-/Benachrichtigungsvorhaben | [#18](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/18), [#19](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/19) |

Historische Detailnachweise und frühere Planungsstände bleiben unverändert in Git/Issues erhalten: [HANDOVER vor Abschluss](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/blob/6afa323b09718abc60669cebf9dd787bf9ee5124/HANDOVER.md), [ROADMAP vor Abschluss](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/blob/6afa323b09718abc60669cebf9dd787bf9ee5124/ROADMAP.md), [Steuerungs-Epic #2](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/2).

## Was bereits vorliegt

CP-17: private qualifizierte Windows-Portable-Pakete, Go 1.27.5, lokales Webinterface, read-only Discovery, V2-DPAPI-Inventar, gemeinsame/individuelle Credentials, Zertifikat-Pinning, direkte ICMP-/Auth-/begrenzte TCP-Tests. Reale Discovery und Digest 5/5, V2-Autoload bestätigt. Senderseitiger TCP-Test belegt, Empfänger-Goodput nicht verifiziert; Messdienste wieder deaktiviert. Details, Testnachweise und offene Nachweise siehe Epic und FMHC-1. M04 Monitoring und M05 TLS-/Trust-Diagnostik implementiert und nativ abgenommen. Kontrollierter manueller Einzelclient-Reconnect (#21) integriert; keine automatische Recovery oder Router-/Repeater-Neustartfunktion, kein Release.

## Nächster Schritt

Nach qualifizierter Integration von FMHC-29 ist keine weitere Implementierung freigegeben. Eigentümer entscheidet das nächste kleine Arbeitspaket aus dem Backlog. Kein erneuter Q7.2-/CP12-Work, keine Wiederholung bestandener Bestandsabnahmen ohne neuen Grund, keine automatische Geräteoperation oder regelmäßige aktive Durchsatzmessung.

## Offene Punkte und Grenzen

Keine bestätigte Störungsursache, keine empirischen Langzeit-Baselines oder validierten Warnschwellen. Clientpfade ohne verbundene Clients nicht direkt messbar. Semantik/Aktualität der Telemetrie, Messstandort, Storage, Host, Intervalle, Zielversion und Abnahmekriterien der neuen Version im Epic konkretisieren. Bisherige Architektur-/Toolchain-Freigaben galten FMHC-1, Fortgeltung für neue Issues abstimmen. Private Eigennutzung bleibt verbindlich. V1-Migration, Batch-Zertifikatsimport, historische Topologie nach Neustart, lokaler Rohdatenexport und Empfänger-Goodput nicht ausdrücklich abgenommen; kein festgestellter Blocker für passive Überwachung.

## Einstieg für neue Chats/Agenten

Ausschließlich über INITIAL_PROMPT.md bootstrappen, Pflichtlektüre und aktuelle Issue-/Ref-/CI-Evidenz gemäß dortigem Gate rekonstruieren. Keine alte ZIP-Version oder frühere Chat-Aussage ungeprüft als aktuellen Repository-Stand übernehmen. Nächsten Auftrag gegen offene Punkte abgleichen. Reale Messdaten und Secrets lokal halten.
