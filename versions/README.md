# Versionen und Entwicklungskandidaten

Minor-Reihe v0.10.x; Working Issue [#99](https://github.com/SaschaP1980/FRITZ-Mesh-Health-Center/issues/99).

Qualifizierte Portable-ZIPs für OpenWrt und Windows werden dauerhaft unter `versions/v<Version>/` abgelegt. Dazu gehören die SHA-256-Prüfsummen und der exakte GitHub-Source-Commit. Neue Builds erhalten grundsätzlich eine neue Patch-Version. Bei erneutem Build derselben Version werden die bisherigen Artefakte samt Prüfsummen und Manifest ersetzt; Checkpoint nur im Manifest. Andere Versionsordner bleiben unverändert. Windows ist nur Build-Ziel. Native OpenWrt-Abnahme und reguläre PR-/CI-Gates bleiben unverändert; Kandidaten sind keine offiziellen Releases. Keine privaten Daten oder Zugangsdaten archivieren.

Siehe [Release-Prozess](../docs/RELEASE_PROCESS.md).
