# Versionen und Entwicklungskandidaten

Minor-Reihe v0.10.x; Working Issue [#99](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/99).

Qualifizierte Portable-ZIPs für OpenWrt und Windows werden dauerhaft unter `versions/v<Version>/` abgelegt. Dazu gehören die SHA-256-Prüfsummen und der exakte GitHub-Source-Commit. Jeder neue Produktbuild erhält eine neue Patch-Version. Bereits archivierte Versionsordner werden nicht überschrieben; Checkpoints bleiben interne Arbeitskennungen. Andere Versionsordner bleiben unverändert. Windows ist nur Build-Ziel. Native OpenWrt-Abnahme und reguläre PR-/CI-Gates bleiben unverändert; Kandidaten sind keine offiziellen Releases. Keine privaten Daten oder Zugangsdaten archivieren.

Siehe [Release-Prozess](../docs/RELEASE_PROCESS.md).

## Automatisches OpenWrt-Deployment

Kanonisches, eigenständiges Windows-PowerShell-Skript: [`tools/deployment/Install-FMHC.ps1`](../tools/deployment/Install-FMHC.ps1). Einmal lokal speichern; das Skript bezieht anschließend automatisch das neueste technisch qualifizierte OpenWrt-Paket aus allen Branches (auch Work-Branches), numerisch nach Version und Checkpoint. Divergierende gleichrangige Builds werden nicht automatisch gewählt. Es prüft Manifest, GitHub-CI-Run und alle drei Jobs, Archivgröße, SHA-256, interne Metadaten und Dateiprüfsummen vor SSH. Native Abnahme kann noch ausstehen. Kein stiller Fallback bei Netzwerk- oder Integritätsfehlern.

```powershell
# Einmalige lokale Konfiguration (nicht in Git speichern):
$env:FMHC_TARGET = 'root@<OpenWrt-Host>'
$env:FMHC_UUID = '<USB-UUID>'
# Ungefährlicher Test ohne SSH:
.\Install-FMHC.ps1 -ValidateOnly
# Reguläres Update mit Offline-Backup:
.\Install-FMHC.ps1
# Optional explizit eingrenzen:
.\Install-FMHC.ps1 -Branch 'work/FMHC-99' -Version '0.10.0' -ValidateOnly
# Lokale ZIP statt GitHub:
.\Install-FMHC.ps1 -Package 'C:\Pfad\fmhc.zip' -ValidateOnly
# Oder ausschließlich lokale Paket-Suche:
.\Install-FMHC.ps1 -LocalOnly
```

Standardpfade: `C:\FMHC-Deployment`, `/mnt/meshmonitor`, `$env:USERPROFILE\.ssh\fmhc_deployment`. Alternativ Parameter `-Base`, `-Target`, `-Mount`, `-Uuid`, `-Key`. Ein optionaler `FMHC_GITHUB_TOKEN` mit minimalen Leserechten erhöht das REST-API-Kontingent; niemals im Skript hinterlegen. Das alte `scripts/Install-FMHC.ps1` bleibt als lokaler Legacy-Helper erhalten. Kein Selbstupdate des ausgeführten Skripts, keine automatische Datenrücksicherung und keine offizielle Release-Freigabe durch den Download.

## Einfacher OpenWrt-Entwicklungsupdater ab v0.10.7 (FMHC-100 A)

Unter Einstellungen → System → Software-Updates den gewünschten GitHub-Branch auswählen, auf Updates prüfen und das Update bestätigen. Die Branchliste stammt aus der GitHub-API. Neuere archivierte Versionen unter `versions/vX.Y.Z/` werden anhand des gepinnten Branch-Commits, BUILD-MANIFEST.json und SHA256SUMS.txt geprüft. Keine Signierung oder zusätzliche native Freigabedatei für diesen Entwicklungsablauf. HTTPS und SHA-256 prüfen Integrität gegenüber der gewählten Quelle, nicht unabhängig deren Urheberschaft. Keine automatische Installation oder Backup-Erstellung. Die erste v0.10.7-Installation erfolgt per bisherigem Deployment; der native Web-Update-Test benötigt eine neuere Version. Bei Dienstunterbrechung wird auf die erneute Anmeldung gewartet.

## Geschützter OpenWrt-Updatekanal (bisheriger Ablauf, bis v0.10.6)
Der Update-Check verwendet ausschließlich Ed25519-verifizierte Kataloge auf main:
`versions/update-channel/openwrt.json` für den stabilen Kanal und
`versions/update-channel/development/<SHA-256 des Branchnamens>/openwrt.json`
für einen explizit gewählten Entwicklungsbranch, jeweils mit separater
`.sig`-Datei. Das Paket wird anhand des signierten exakten Archive-Commits
bezogen. Die Kataloge sind getrennt von der PS-Deployment-Suche nach
CI-Kandidaten. Ein CI-Archiv allein macht einen Build nicht im App-Updater verfügbar.

Einmalige Schlüsselprovisionierung durch den Owner: auf einem vertrauenswürdigen
Rechner `go run ./cmd/fmhc-update-sign -generate-key <neues-privates-verzeichnis>`
aufrufen. Nur `public-key.txt` nach `internal/update/public-key.txt` übernehmen.
`signing-seed.txt` ausschließlich als Environment-Secret
`FMHC_UPDATE_SIGNING_SEED` im geschützten GitHub-Environment
`fmhc-signing` hinterlegen, nie ins Git, Chat oder auf den Router.
Das Environment muss main als einzigen Deployment-Branch zulassen und einen
Owner-Freigabeschritt vor Signierung verlangen.

Workflow `update-sign.yml` läuft manuell ausschließlich mit vertrauenswürdigem
Code auf main. Er prüft Original-CI, exakten Archive-Commit und Artefaktbytes.
Für den stabilen Kanal ist native Abnahme verpflichtend; Entwicklungsmetadaten
dürfen nach ausdrücklicher Freigabe mit ausstehender nativer Abnahme signiert
werden. Der Workflow liefert signierte Metadaten zur kontrollierten Publikation,
keinen automatisch aktiven Updatepointer. Eine fehlende oder ungültige Signatur,
ein fehlender Katalog oder abgelaufene Metadaten blockieren den Kanal.

OpenWrt: Das geprüfte Paket kann auf dem verifizierten USB-Datenträger vorbereitet
werden. Der unabhängige Helper führt nach expliziter Bestätigung und qualifiziertem
Build den Stop/Switch/Start/Readiness-/Rollback-Ablauf aus; native Qualifikation
und tatsächliche Katalogsignierung sind gesonderte Gates. Keine automatische
Installation. Schlüsselrotation und Widerruf sind getrennt festzulegen.
