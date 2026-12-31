# Release Process – initialer Vertrag

Stand 2026-12-21. Adaptiert aus [Lenovo Release Process](https://github.com/SaschaP1980/LenovoBootSelector/blob/fe1c8d2ed65bb3a0052ab858054a9d004dbac9e8/docs/RELEASE_PROCESS.md) und [Development Guidelines](https://github.com/SaschaP1980/LenovoBootSelector/blob/fe1c8d2ed65bb3a0052ab858054a9d004dbac9e8/docs/DEVELOPMENT_GUIDELINES.md). FMHC-1 enthält im Work-Path einen Versionsinput sowie CI- und manuell auslösbare Release-Qualifikationsworkflows; keine Candidate-Automation oder Updater. Dieses Dokument definiert Grundsätze, keine bereits implementierten Gates. Konkrete automatisierte Verträge nach Stack-Auswahl gesondert freigeben, implementieren und qualifizieren.

## Freigegebener Rahmen für FMHC-1 (noch nicht implementiert)

Gemäß [Nutzerfreigabe in FMHC-1](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/1) vom 2026-12-11: exakt versionierte Go-Toolchain 1.27.5, Windows x64, portable EXE mit integriertem Webinterface, SemVer mit erster Zielversion v0.1.0, modulare Repository-Struktur, GitHub Actions für CI/Tests/Release-Qualifikation sowie reproduzierbare ZIP-Artefakte und SHA-256-Prüfsummen.

Der [Toolchain-, Packaging- und CI-Plan](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/1#issuecomment-7624874061) konkretisiert mögliche Umsetzungsschritte (unter anderem genaue Build-Metadaten, unabhängige Clean-Builds unter vergleichbaren Bedingungen, ZIP-Integritäts- und Hash-Prüfung, Windows-Native-Smoke und exakte Source-SHA-Zuordnung). Konkrete Workflow-/Packaging-Details werden im autorisierten Work-Path festgelegt und qualifiziert; die tatsächlichen Workflow-Läufe und Artefakte sind unabhängig zu qualifizieren. v0.1.0 ist ein Ziel, kein bestehendes Release. Toolchain-Verfügbarkeit und Sicherheitslage beim Start prüfen; bei notwendiger Änderung Freigabe einholen. Die [Nutzungsentscheidung vom 21.12.2026](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/1#issuecomment-7901386434) erlaubt öffentliche Repository-Einsicht nach Abschluss der Veröffentlichungsvorbereitung, ohne Open-Source-Lizenz oder zusätzliche Weiterverbreitungsrechte am eigenen FMHC-Code. Offizielle öffentliche Binär-Releases erfordern eine separate Freigabe. Siehe LICENSE und THIRD-PARTY-NOTICES.txt. Drittanbieterrechte bleiben unberührt.

Die spätere ausdrückliche Implementierungsfreigabe ist im Issue-Body dokumentiert. Keine Geräteoperationen. Öffentliche CI-Logs und -Artefakte müssen vor Umstellung auf öffentliche Sichtbarkeit geprüft werden. Der manuelle Release-Qualifikationsworkflow behält die private Sichtbarkeitsprüfung bis zu einer gesonderten Freigabe für öffentliche Binär-Releases; reguläre CI ist davon unabhängig. Binärpaket muss unveränderte Go-Lizenz-/Patentdateien der gepinnten Toolchain und Standardbibliotheks-Vendor-Module enthalten; neue Abhängigkeiten oder Toolchain-Änderungen blockieren Packaging bis zur erneuten Prüfung. SHA-256 der Hinweise in BUILD-INFO.json, eigenständige ZIP-Prüfung und native Verifikation sind Pflicht.

## Verbindliche Produktversionierung (18.12.2026)

Die Produktversion folgt dem Schema `MAJOR.MINOR.PATCH`. Der Owner legt einen Major-Sprung ausdrücklich fest; er erfolgt niemals automatisch. Ein neues Feature oder eine funktionale Erweiterung erhöht MINOR und setzt PATCH auf null. Ausschließliche Fehlerkorrekturen erhöhen PATCH. Enthält ein Vorhaben Feature und Bugfix, zählt es einmal als Minor. Bei Major werden MINOR und PATCH auf null gesetzt.

Das Issue und das Work-Path-Ledger benennen den Ausgangsstand sowie die Zielversion vor Produktänderungen; `VERSION` ist der zentrale Maschineninput (ohne v-Präfix), `CHANGELOG.md` dokumentiert die Änderungen. Die Zielversion wird auf dem Work-Branch umgesetzt. Checkpoints, technische Korrekturen innerhalb desselben Vorhabens, CI-Wiederholungen und reine Dokumentation erzeugen keinen zusätzlichen Versionssprung. Checkpoint und exakten Source-SHA zusätzlich zur Version als Entwicklungsstand ausweisen. BUILD_CHECKPOINT enthält die numerische Checkpoint-Nummer zum VERSION-Stand; bei jedem neuen Checkpoint aktualisieren, bei neuer Produktversion neu beginnen. BUILD-INFO.json übernimmt diesen Wert für die Deployment-Auswahl. Keine Tag-/Release-Veröffentlichung ohne vollständige Qualifikation und erforderliche native Owner-Abnahme gemäß Release Process.

Erste Anwendung: [FMHC-44](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/44) ist ein Enhancement (Reconnect-Erweiterung einschließlich Regression); Ausgang `0.1.0`, Ziel `0.2.0`. Der Versionssprung auf dem Work-Branch ist kein veröffentlichtes Release.

## Download-Vertrag (aktualisiert 23.12.2026)

Verbindliche Eigentümervorgabe: jeder CI-Build erzeugt zwei getrennte, reproduzierbare ZIP-Dateien aus demselben Commit: Windows x64 und OpenWrt (Linux MIPS big-endian softfloat, CGO aus). Beide werden auf Linux gebaut; Windows ist ausschließlich Build-Ziel, keine Entwicklungs- oder Testumgebung ohne ausdrückliche Freigabe. OpenWrt bleibt native Referenzplattform. Nach einmaligem Entpacken ist die Anwendung direkt startbereit. Auf ZIP-Root-Ebene ausschließlich BUILD-INFO.json, CHANGELOG.md, FRITZ-Mesh-Health-Center.exe, LICENSE, README.md, THIRD-PARTY-NOTICES.txt und licenses/. Keine zusätzlichen Oberordner, verschachtelten ZIPs, Source-ZIPs oder separaten Quellcodepakete im Download-Angebot.

OpenWrt-ZIP enthält fmhc, BUILD-INFO.json, CHANGELOG.md, README-OpenWrt.txt, fmhc.init, fmhc-service, install-service.sh, SHA256SUMS.txt, LICENSE, THIRD-PARTY-NOTICES.txt und licenses/ direkt auf Root-Ebene. Keine EXE oder Konfigurations-/Nutzerdaten.

Git bleibt kanonische Source-Basis. Interne Source-Extraktion zur reproduzierbaren Clean-Build-Qualifikation und SHA-256-Nachweise bleiben verpflichtend. GitHub Actions darf intern ein äußeres Artifact-ZIP erzeugen; dieses ist ausdrücklich **kein** zulässiger Nutzerdownload, wenn es das Portable-ZIP nochmals umschließt. Vor Auslieferung das CI-qualifizierte innere Portable-ZIP unverändert extrahieren, SHA-256 gegen exakte CI-Evidenz, ZIP-Integrität, Root-Einträge und Abwesenheit verschachtelter ZIPs prüfen und ausschließlich die direkt nutzbare Datei anbieten. Kein erneutes Verpacken. Falls direkter Dateizugriff nicht möglich ist, Einschränkung transparent melden, statt das äußere Artifact als vertragskonformen Download auszugeben. Keine neue Release-Freigabe.

## Entwicklungsabschluss und Veröffentlichung

Dokumentations-only: atomarer verifizierter main-Commit, kein Produktrelease. Für ausführbare Änderungen Scope, Zielversion nach verbindlicher Produktversionierung, Issue, Testplan, erlaubte/geschützte Dateien dokumentieren. Major/Minor/Patch grundsätzlich Issue-backed, eng begrenzter Hotfix kann nach expliziter Freigabe direkt erfolgen; Root cause, RED/GREEN und Release-Evidenz dennoch dauerhaft festhalten. Work-Path für riskante/mehrphasige Arbeiten; normale kleine Patches atomar.

Vor Candidate-/Release-Exposition:
- exakter finaler Quell-SHA, aktueller main und intendierter Diff;
- fokussierte RED→GREEN Regressionen, relevante Syntax-/Contract-/Boundary-/Integration-/Safety-Checks;
- komplette anwendbare Pflichtmatrix auf exaktem finalen SHA (Development Completion);
- deterministische Generierung, saubere Artefakte, keine privaten Konfigurationen, Logs oder Secrets;
- Dokumentation, Changelog, Migration-/Kompatibilitätsangaben konsistent.

Candidate ist release-ready, kein absichtlich fehlerhafter Testträger. Bei fehlender Pflichtqualifikation BLOCKED. Falls später Candidate/Release-Refs und gehostete Pipelines eingerichtet werden: exakte SHA-Bindung, keine unkontrollierten Änderungen nach Qualifikation, bei Drift neu qualifizieren. Automatisierte Gates müssen tatsächliche Tests ausführen, nicht bloß Text/Behauptungen prüfen.

## Verifikation und Abnahme

Vor erfolgreicher Meldung tatsächlichen Publikationsstand, finalen main, für ausführbare Entwicklung zwingenden PR/Merge nach Development Guidelines/GitHub How-To, tatsächliche automatische Head-Branch-Löschung und exakte Main-Push-CI PASS, bei Release zusätzlich Tag/Commit, Assets, Größen/Hashes, Test-/Workflow-Resultate und ggf. reproduzierbaren Clean-Rebuild prüfen. Nicht verfügbare Evidenz kennzeichnen; keine hypothetischen Statuskontexte. Keine doppelte Validierung ohne distinct risk.

Technische Qualifikation und Issue-spezifische Nutzer-/Native-/Geräteabnahme getrennt führen. Ein technisch qualifiziertes Testpaket kann vor der nativen Abnahme übergeben werden; erforderliche native Abnahme muss aber vor dem PR-Merge nach main vorliegen. Issue bis zur verifizierten Integration, Branch-Bereinigung und Main-CI PASS offen lassen. N/A nur mit fachlicher Begründung. Ein PR-Merge ist kein Release. Dies erlaubt keinesfalls produktive FRITZ!-Recovery vor der dafür erforderlichen gesonderten Freigabe und Sicherheitsqualifikation. Kein reales Reboot allein zur Build-Verifikation.

Fehler nach Publikation klassifizieren (Produkt, Pipeline, externe Infrastruktur, Umgebung/Toollimitation), tatsächlichen Zustand direkt lesen und nur den fehlenden/fehlerhaften Schritt korrigieren. Keine blind neuen Releases/Tags oder unkontrollierten Retry-Schleifen. Genaue Evidenz in Rolling Comment oder dauerhafter Release-Historie. Abschlussformat siehe BUILD_DEPLOYMENT_REPORTING.

## Dauerhaftes Versionsarchiv (Owner-Auftrag 31.12.2026)

Nach bestätigter technischer Qualifikation die unveränderten inneren Portable-ZIPs beider Plattformen mit SHA-256 und exakter Source-SHA-Zuordnung unter `versions/v<Version>/` im Repository ablegen. Jeder neue Produktbuild erhält eine neue Patch-Version; bereits archivierte Versionsordner werden nicht überschrieben. Checkpoints bleiben interne Arbeitskennungen. Andere Versionsordner unverändert lassen. Keine Kundendaten, keine zusätzliche Tag-/Release-Freigabe. Die Archivierung ändert die native Abnahme und Merge-Gates nicht.


## FMHC-100 A – signierte Updatekataloge (v0.10.1 CP2)

- GitHub CI baut alle Branches. Branch-Builds bleiben Entwicklungskandidaten;
  die Auswahl erfolgt explizit in Einstellungen → System → Software-Updates.
- Die öffentliche Ed25519-Prüfidentität ist im Programm eingebettet. Der
  private Seed gehört ausschließlich in das geschützte Environment
  `fmhc-signing` als Secret `FMHC_UPDATE_SIGNING_SEED`; niemals in Git, Chat oder Logs.
- Signierung ausschließlich aus dem überprüften Workflow auf `main` mit
  expliziter Freigabe durch den Eigentümer. Der Eingabeparameter `branch`
  darf auch jeden zulässigen Entwicklungsbranch bezeichnen. Die ZIP-Datei
  und Metadaten werden aus dem exakten Archiv-Commit als Daten geladen;
  kein Branch-Checkout und keine Ausführung von Kandidatencode.
- Der Archiv-Commit muss der aktuelle Head des ausgewählten Branches sein.
  Er muss den ausgewiesenen Source-Commit enthalten. CI-Definition muss
  bytegleich mit der vertrauenswürdigen Main-Definition sein; Run, Branch,
  Commit, drei Jobs, Artefakt-ID, Digest und ZIP-Bytes müssen übereinstimmen.
  Das Originalartefakt muss noch verfügbar sein (14 Tage CI-Aufbewahrung).
- Stable/main verlangt dokumentierte native Abnahme und explizite Bestätigung.
  Entwicklungsbranches dürfen technisch qualifizierte, nativ noch nicht
  abgenommene Kandidaten liefern, aber nur nach ausdrücklicher Freigabe.
- Das signierte Workflow-Artefakt enthält `openwrt.json`, `openwrt.json.sig`
  und `catalog-path.txt`. Beide signierten Dateien müssen gemeinsam über
  einen kontrollierten Commit/PR unter dem angegebenen Pfad in main
  veröffentlicht werden. Stable: `versions/update-channel/openwrt.json`;
  Entwicklung: `versions/update-channel/development/<SHA256 des exakten
  UTF-8-Branchnamens>/openwrt.json`. Das jeweilige Paket wird ausschließlich
  über seinen vollständigen Archiv-Commit unter `versions/vX.Y.Z/` bezogen.
  Kataloge sind 30 Tage gültig. Eine Branch-Löschung erfordert vorherige
  Entscheidung zur Kataloggültigkeit und Paketverfügbarkeit.
- Keine automatische Veröffentlichung, keine Installation, kein Rollback in
  CP2; die unabhängige Wiederherstellbarkeit (#64) und native Tests sind
  weiterhin verbindliche Gates. Gleiche Version mit höherem Checkpoint ist
  prüfbar, geringere Version/Checkpoint oder abweichender Commit bei gleicher
  Kennung nicht. Bei unbekanntem installiertem Checkpoint wird ein
  gleichversioniges Update gesperrt.
- Bootstrap: zuerst CP2 ohne Signierung über den regulären Work-Branch/CI
  qualifizieren und nativ abnehmen; dann den Signierworkflow per PR in main
  integrieren. Erst danach Secret einrichten und echte Signierung testen.
  Die CI-Definition eines signierbaren Kandidaten muss der dann geltenden
  Main-Version entsprechen; ältere Kandidaten gegebenenfalls neu bauen.

### v0.10.2 – vollständige Paketprüfung vor Installation
Explizite authentifizierte POST-Prüfung der gewählten Branch-Identität; keine Query-Parameter.
Nach bestätigter Auswahl werden Katalog und Ed25519-Signatur erneut verifiziert,
Archiv-SHA und Paketdigest müssen unverändert sein. Nur bei gestopptem Monitoring,
ohne konkurrierenden kritischen Vorgang, auf dem bereits geprüften externen
USB-Dateisystem: privater, sofort unlinkter Dateideskriptor mit 16 MiB Reserve
für bestehende Arbeit, maximal 32 MiB Transport, kein RAM-/Flash-Fallback.
ZIP-Dateisatz und Build-Identität werden vollständig überprüft. Kein Extrahieren,
kein Start des Kandidaten, keine dauerhafte Bereitstellung. Keine Installation,
keine Behauptung qualifizierter Recovery. HTTP-Abbruch beendet die Übertragung;
die Datei ist bei Deskriptor-Schließung entfernt. Native Prüfung ausstehend.
