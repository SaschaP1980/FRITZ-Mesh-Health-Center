# Versionen und Entwicklungskandidaten

Minor-Reihe v0.10.x; Working Issue [#99](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/99).

Qualifizierte Portable-ZIPs für OpenWrt und Windows werden dauerhaft unter `versions/v<Version>/` abgelegt. Dazu gehören die SHA-256-Prüfsummen und der exakte GitHub-Source-Commit. Neue Builds erhalten grundsätzlich eine neue Patch-Version. Bei erneutem Build derselben Version werden die bisherigen Artefakte samt Prüfsummen und Manifest ersetzt; Checkpoint nur im Manifest. Andere Versionsordner bleiben unverändert. Windows ist nur Build-Ziel. Native OpenWrt-Abnahme und reguläre PR-/CI-Gates bleiben unverändert; Kandidaten sind keine offiziellen Releases. Keine privaten Daten oder Zugangsdaten archivieren.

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
