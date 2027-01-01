FRITZ!Mesh Health Center – OpenWrt MIPS softfloat
Ziel: FRITZ!Box 7362 SL mit OpenWrt.
Version, Quellcommit und Toolchain: BUILD-INFO.json.
Dieses Paket ist ein CI-Testbuild, keine native Abnahme oder Release-Freigabe.

UPGRADE (Dienst bereits installiert):
1. Vorhandenen Dienst stoppen und deaktivieren; pidof fmhc muss leer bleiben.
   Datenordner und Schlüssel getrennt geschützt sichern. Alte Version behalten.
2. ZIP auf PC entpacken und alle Dateien in neuen USB-Unterordner übertragen
   (z.B. fmhc-NEUE-VERSION). Auf dem Router im neuen Ordner:
     chmod 700 fmhc
     sha256sum -c SHA256SUMS
     cp -p ../fmhc-ALTE-VERSION/fmhc.ini ./fmhc.ini
     ./fmhc --version
     ./fmhc --self-test
   Kein init-lan, kein Reset, kein Löschen von /etc/fmhc/credential.key
   oder fmhc-data. Der Selbsttest verwendet nur synthetische Daten.
3. USB-UUID mit block info prüfen, mit Mount aus mount abgleichen.
   Read-only Service-Preflight, ohne App-Start und ohne Daten-Schreibzugriff:
     sh fmhc-service /mnt/MOUNT USB_UUID fmhc-NEUE-VERSION --check
   Erwartet FMHC_MOUNT_GUARD=PASS. Falsche UUID muss scheitern.
   Danach:
     sh install-service.sh /mnt/MOUNT USB_UUID --upgrade
   MOUNT und UUID durch die tatsächlichen Werte ersetzen.
   Expliziter Upgrade-Pfad für deaktivierten, gestoppten Dienst; vorhandene
   Dienstdateien werden in service-backup im neuen USB-Versionsordner gesichert.
   Bei neuer Installation ohne vorherigen Dienst --upgrade weglassen.
   Kein automatischer Start, keine Änderung von Netzwerk/Firewall/Mounts.
4. Zunächst ohne Boot-Aktivierung prüfen:
     /etc/init.d/fmhc start
     logread -e fmhc
   Auf FMHC_MOUNT_GUARD=PASS und FMHC_STARTUP=ready warten; erst dann Web-UI
   prüfen. Monitoring nutzt gültige gespeicherte Einstellungen. Der Startscan
   kann bei großer Historie dauern, nicht mit ready verwechseln.
5. Native Stopprüfung:
     /etc/init.d/fmhc stop
     pidof fmhc
     logread -e fmhc
   Erwartet FMHC_SHUTDOWN=PASS, kein FMHC-PID, kein procd-SIGKILL.
   Stop auch während Monitoring und während Startvalidierung wiederholen.
   History-Integrität mit Offline-Backup prüfen. Erst nach Abnahme:
     /etc/init.d/fmhc enable
     /etc/init.d/fmhc start
   SSH darf danach geschlossen werden. Reboot-Test gesondert nach Freigabe.
SERVICE:
  /etc/init.d/fmhc stop|start|status|restart|disable
  UI-Beenden kann einen procd-Neustart auslösen.
  USB nicht im Schreibbetrieb herausziehen. Bei Mount-Verlust bleibt der
  Datenpfad an das ursprüngliche Verzeichnis gebunden. Nach erschöpften
  Startversuchen richtigen USB-Mount prüfen und Dienst manuell starten.
ROLLBACK:
  Dienst stoppen/deaktivieren. Alte Dienstdateien gesichert im neuen
  Versionsordner; Nur zuvor qualifizierte Version mit kompatiblem Datenformat verwenden.
PASSWORT:
  Nicht leer, gültiges UTF-8. Bestehende Passwörter bleiben unverändert.
  PBKDF2 20.000 neue, Legacy 600.000 weiterhin lesbar. Keine WAN-Freigabe.

WICHTIG ab v0.9.6 CP1: Die 365-Tage-Rohdatenhaltung verwendet Hardlinks auf
dem USB-Datenträger und signierte Tagesindizes. Vor Installation Dienst
stoppen und das gesamte FMHC-Datenverzeichnis offline auf ein separates
sicheres Medium sichern (inklusive lokaler Identitätsschlüssel, vertraulich).
Der bisherige --backup-history/--restore-history-Vertrag unterstützt die
Cold-Struktur noch nicht und bricht ausdrücklich ab. Keine Rückstufung auf
ein älteres Binary mit neuer Cold-Struktur. Native Abnahme ausstehend.

History V3 ab 0.9.9: ausschließlich vorhandene V2-Rohdaten/Kaltbestand und
V2-Archiv verwenden. V1-only-Daten werden nicht ausgewertet; alter V1-Bestand
bleibt auf USB unverändert. Gültige frühere V2-Importe bleiben erhalten.
Vor Upgrade vollständig offline sichern (Datenverzeichnis, Schlüssel,
Dienstkonfiguration, Launcher und altes Programm), auf separatem Medium
verifizieren. Integriertes Cold-/V3-Backup/Restore weiterhin nicht qualifiziert.
Nach Start FMHC_HISTORY_V3=ready, source=history-v2 legacy_v1=ignored und
historische Auswertung prüfen. Native Abnahme vor Produktion, kein Downgrade
in-place ohne qualifizierte Rücksicherung.

In-App-Update (Entwicklungsstand 0.10.4)
-------------------------------------
Das signierte Paket wird bei gestopptem Monitoring auf dem USB-Datenträger
vorbereitet. Eine zweite ausdrückliche Bestätigung startet einen unabhängigen
Installationshelper. Er stoppt FMHC, wechselt den UCI-Release-Slot und startet
FMHC erneut; die bestehende Konfiguration wird kopiert, gemeinsame Daten werden
nicht absichtlich migriert. Der alte Slot bleibt erhalten. Der Launcher muss
vorher über das normale Deploymentscript installiert worden sein.
Die Installation bleibt ohne native Freigabe für das exakte Buildpaar gesperrt.
Die Qualifikationsdatei /etc/fmhc/update-qualification.json darf erst nach
nativer Kompatibilitäts- und Ressourcenqualifikation durch den Eigentümer
erstellt werden. Kein automatischer Installationslauf, keine ungeprüfte
Freigabe. Unterbrochene bestätigte Transaktionen werden beim Dienststart
erkannt; bei unklarer Sicherheit bleibt der Dienst gesperrt.
