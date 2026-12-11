# Anforderungen

Stand 2026-12-11. Quelle der bestätigten Anforderungen: Projektgespräch mit dem Nutzer. Weitere technische Anforderungen sind abgeleitete Entwurfsregeln; Zahlenwerte sind keine bereits beschlossenen Grenzwerte.

## Bestätigte Kernanforderungen

| ID | Anforderung |
|---|---|
| REQ-001 | Schleichende Verbindungsverschlechterungen möglichst vor einer wahrnehmbaren Streaming-/Video-Call-Störung erkennen. |
| REQ-002 | Nach Möglichkeit gezielte Wiederherstellung vor der Nutzerstörung. |
| REQ-003 | Keine permanent verfügbaren Endgeräte an den Repeatern als Voraussetzung. |
| REQ-004 | Betroffene APs gezielt innerhalb eines konfigurierbaren Wartungsfensters oder nach Benutzerbestätigung neu starten können. |

## Abgeleitete funktionale Anforderungen (Entwurf)

| ID | Anforderung |
|---|---|
| FR-001 | Geräte und Parent-Beziehungen dynamisch erfassen; Uplink-Typ und Änderungen historisieren, soweit nachweisbar. |
| FR-002 | Pro Gerät/Pfad Erreichbarkeit, RTT-Verteilung, Laufzeitschwankungen und Paketverlust messen. |
| FR-003 | Verfügbare Linkraten, RSSI, Funkparameter, Fehlerzähler, Auslastung, Betriebszeit und Ereignisse erfassen; Fähigkeiten individuell nachweisen. |
| FR-004 | Tatsächlichen Nutzdatendurchsatz nur bei geeignetem nachgewiesenem Endpunkt messen; Linkrate und Durchsatz strikt unterscheiden. |
| FR-005 | Gerätespezifische Baselines und persistente Trends erkennen; Topologie, Last, Datenalter und Messunsicherheit berücksichtigen. |
| FR-006 | Bei Auffälligkeiten vertiefte, begrenzte Diagnose durchführen und wahrscheinliche betroffene Strecke dokumentieren. |
| FR-007 | Recovery im Beobachtungsmodus zunächst nur empfehlen; später freigegebene Policy mit Zeitfenster oder Benutzerbestätigung ausführen. |
| FR-008 | Vor Recovery Zielidentität, Zustand und abhängige Pfade erneut prüfen, Evidenz sichern und danach Wiederherstellung verifizieren. |
| FR-009 | Verlauf, Diagnosen, geplante und ausgeführte Recovery sowie deren Wirkung lokal nachvollziehbar darstellen und exportieren. |
| FR-010 | Optional verfügbare Clients dürfen ergänzende Telemetrie liefern, niemals Voraussetzung der Kernüberwachung sein. |

## Nichtfunktionale Anforderungen (Entwurf)

- Lokaler Dauerbetrieb ohne zwingende Cloud-Abhängigkeit; geringer Ressourcenverbrauch und begrenzte Messlast.
- Robust gegen Netzunterbrechungen, Host-Neustarts, Zeitumstellungen und fehlende/veraltete Daten.
- Recovery standardmäßig deaktiviert, ein Vorgang gleichzeitig, begrenzte Wiederholungen, Cooldown, Schutz des Mesh Masters.
- Zugangsdaten und Rohdiagnosen lokal schützen; keine Secrets in Logs oder Git.
- Messwerte mit Zeitstempel, Herkunft, Einheit, Richtung und Qualität; unbekannt/unsupported/stale statt erfundener Nullwerte.
- Reproduzierbare Tests, nachvollziehbare Entscheidungen und getrennte Abnahme von Simulation und realem Betrieb.

## Erfolgskriterien

Im Beobachtungsbetrieb reale oder kontrolliert reproduzierte Verschlechterungen vor einer Nutzerbeeinträchtigung erkennen, Fehlalarme und Erkennungsvorlauf dokumentieren. Recovery muss nachweislich eine messbare Verbesserung gegenüber dem Vorzustand bewirken oder als nicht erfolgreich bzw. nicht verifizierbar klassifiziert werden. Konkrete Zielwerte für Vorlauf, Erkennungsrate und Fehlalarme erst anhand realer Evidenz festlegen.

## Messgrenzen / Nichtziele

Keine Garantie für Erkennung jeder möglichen Client-Störung, insbesondere ohne verbundenen Client. Kein pauschales tägliches Neustarten als Ersatz für Diagnose. Kein Schluss von guter Ping-Erreichbarkeit auf gute WLAN-Leistung; kein Schluss von hoher PHY-Linkrate auf hohen Nutzdatendurchsatz. Keine Änderung der Netzwerkkonfiguration in Phase 0.
