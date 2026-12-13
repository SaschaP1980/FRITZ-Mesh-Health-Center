# Handover – FRITZ!Mesh Health Center

Stand: 2026-12-13
Projektphase: Phase 0 (PoC) durch Eigentümer abgeschlossen; Planung der ersten Monitoring-Version im Steuerungs-Epic #2.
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
- Kanonisches Planungs-Epic: [#2 – erste lauffähige Monitoring-Version](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/2), offen. Einzel-Issues aus dem Epic nach Spezifikation und ausdrücklicher Implementierungsfreigabe ableiten. M01 FMHC-3 und M02 FMHC-4 abgeschlossen. Aktives autorisiertes Implementierungs-Issue [FMHC-5 – M03](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/5), work/FMHC-5, [Rolling Ledger](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/5#issuecomment-7674706257). Work-Head und CI beim Einstieg direkt prüfen. M03 native Persistenz-/Export-Evidenz PASS; ausdrückliche Schließfreigabe ausstehend.
- Autorisiertes Architektur-Issue [FMHC-6 – PAL](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/6), work/FMHC-6, [Rolling Ledger](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/6#issuecomment-7675266224). Abhängiger Branch ab exaktem M03-Work-Stand f9c60a88e876782abbf19ed9ef706a64a34636e1; M03 nicht implizit mergen. Vor M04 PAL und M03 getrennt abschließen; tatsächlichen CI-/Abnahmestand aus Ledger und GitHub rekonstruieren.
- PoC: [FMHC-1](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/1), am 2026-12-13 ausdrücklich geschlossen; [terminaler Rolling Comment](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/1#issuecomment-7625100414). Historische Evidenz und offene Messgrenzen dort und im Epic.
- Qualifizierte technische Referenz: CP-17 `931c2eb90625b57356e0459b6e853106d3c4b116` auf work/FMHC-1, [exakte CI](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/actions/runs/49047624794). Work-Branch erhalten. CP-17 wird mit diesem autorisierten Merge in main integriert; kein Tag oder Release. v0.1.0 bisher PoC-Ziel, kein veröffentlichtes Release.
- M01: [FMHC-3](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/3), native 3/3 und CI 49121050084 PASS; Work-SHA 45153bf24453d9e3285c8157e6a3123de7351555 integriert in main via 4320c87bd11948c7f5115d61538376e638c35cb2, Merge-CI 49123294203 4/4 PASS, Issue geschlossen. M02 Work-SHA bdc2208a2a003a7a1623916dd839152eafd11cb3 integriert via a63fb97e041d4c0a364e0edb6ca47f0289e02f89; Work-CI 49124410812 PASS, native 3/3 PASS, Merge-CI 49125566068 4/4 PASS, Issue geschlossen. M03, PAL und M04 abgeschlossen; M05 in FMHC-8 qualifizieren. Kein CP-18-Sammelbuild, keine automatische Fortsetzung von FMHC-1.

## Was bereits vorliegt

CP-17: private qualifizierte Windows-Portable-Pakete, Go 1.27.5, lokales Webinterface, read-only Discovery, V2-DPAPI-Inventar, gemeinsame/individuelle Credentials, Zertifikat-Pinning, direkte ICMP-/Auth-/begrenzte TCP-Tests. Reale Discovery und Digest 5/5, V2-Autoload bestätigt. Senderseitiger TCP-Test belegt, Empfänger-Goodput nicht verifiziert; Messdienste wieder deaktiviert. Details, Testnachweise und offene Nachweise siehe Epic und FMHC-1. M04 Monitoring implementiert und nativ abgenommen; keine Recovery-Implementierung, kein Release.

## Nächster Schritt

Erste Monitoring-Version: primär Master-Telemetrie, ergänzende sparsame Geräte-/ICMP-Abfragen, lokale Zeitreihen/Ereignisse und nachvollziehbare Health-Bewertung im Beobachtungsmodus. M01–M08 im Epic. Konfigurierbares Zertifikatsvertrauen (manuell als Default; automatische Annahme als ausdrücklicher Opt-in) für M05 beschlossen; Implementierungsstand im FMHC-8-Ledger. Keine regelmäßige aktive Durchsatzmessung, keine Recovery-Ausführung.

## Offene Punkte und Grenzen

Keine bestätigte Störungsursache, keine empirischen Langzeit-Baselines oder validierten Warnschwellen. Clientpfade ohne verbundene Clients nicht direkt messbar. Semantik/Aktualität der Telemetrie, Messstandort, Storage, Host, Intervalle, Zielversion und Abnahmekriterien der neuen Version im Epic konkretisieren. Bisherige Architektur-/Toolchain-Freigaben galten FMHC-1, Fortgeltung für neue Issues abstimmen. Private Eigennutzung bleibt verbindlich. V1-Migration, Batch-Zertifikatsimport, historische Topologie nach Neustart, lokaler Rohdatenexport und Empfänger-Goodput nicht ausdrücklich abgenommen; kein festgestellter Blocker für passive Überwachung.

## Einstieg für neue Chats/Agenten

Ausschließlich über INITIAL_PROMPT.md bootstrappen, Pflichtlektüre und aktuelle Issue-/Ref-/CI-Evidenz gemäß dortigem Gate rekonstruieren. Keine alte ZIP-Version oder frühere Chat-Aussage ungeprüft als aktuellen Repository-Stand übernehmen. Nächsten Auftrag gegen offene Punkte abgleichen. Reale Messdaten und Secrets lokal halten.
