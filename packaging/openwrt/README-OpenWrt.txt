FRITZ!Mesh Health Center 0.6.0 CP4 – privater OpenWrt MIPS softfloat Testbuild
Ziel: FRITZ!Box 7362 SL mit OpenWrt. Native CP4-Abnahme noch offen.

CP4: kein externes stat. Native Mount-/Block-/Release-/INI-/Datenprüfung,
read-only Preflight. SIGTERM ab Start, abbrechbare History-Validierung,
Worker-Drain vor Store-Schließung; procd-Timeout unverändert 30s.
CP3: erzwungener Shutdown beobachtet, genaue Ursache noch nicht eindeutig
nachgewiesen. Keine Garantie gegen physisch blockierte I/O.

UPGRADE VON CP3 (Dienst bereits installiert):
1. CP3-Dienst stoppen und deaktivieren; pidof fmhc muss leer bleiben.
   Datenordner und Schlüssel getrennt geschützt sichern. Alte Version behalten.
2. ZIP auf PC entpacken und alle Dateien in neuen USB-Unterordner übertragen
   (z.B. fmhc-0.6.0-CP4). Auf dem Router im neuen Ordner:
     chmod 700 fmhc
     sha256sum -c SHA256SUMS
     cp -p ../fmhc-0.6.0-CP3/fmhc.ini ./fmhc.ini
     ./fmhc --version
     ./fmhc --self-test
   Kein init-lan, kein Reset, kein Löschen von /etc/fmhc/credential.key
   oder fmhc-data. Der Selbsttest verwendet nur synthetische Daten.
3. USB-UUID mit block info prüfen, mit Mount aus mount abgleichen.
   Read-only Service-Preflight, ohne App-Start und ohne Daten-Schreibzugriff:
     sh fmhc-service /mnt/MOUNT USB_UUID fmhc-0.6.0-CP4 --check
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
  Versionsordner; CP3-Dienst nicht erneut produktiv einsetzen (bekannte Fehler).
  CP2 manueller Start mit demselben Datenordner und Schlüssel bleibt möglich.
PASSWORT:
  Nicht leer, gültiges UTF-8. Bestehende Passwörter bleiben unverändert.
  PBKDF2 20.000 neue, Legacy 600.000 weiterhin lesbar. Keine WAN-Freigabe.
