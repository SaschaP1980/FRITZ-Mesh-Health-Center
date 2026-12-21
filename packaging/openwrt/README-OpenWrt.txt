FRITZ!Mesh Health Center 0.6.0 CP3 – privater OpenWrt MIPS softfloat Testbuild
Ziel: FRITZ!Box 7362 SL mit OpenWrt. Native CP3-Abnahme noch offen.

UPGRADE VON CP2:
1. ZIP auf dem PC entpacken und alle Dateien in einen NEUEN Unterordner
   des vorhandenen USB-Mounts übertragen (z.B. fmhc-0.6.0-CP3).
   Den alten Ordner und fmhc-data erhalten. Auf dem Router:
     chmod 700 fmhc
     sha256sum -c SHA256SUMS
     ./fmhc --version
     ./fmhc --self-test
2. Die bestehende fmhc.ini aus CP2 in diesen neuen Ordner kopieren.
   LocalhostOnly=false und Port=50000 bleiben dabei erhalten, falls so konfiguriert.
   Kein init-lan, kein Reset, kein Löschen von /etc/fmhc/credential.key oder fmhc-data.
3. Alte manuelle FMHC-Instanz geordnet beenden (Ctrl+C im Startterminal,
   oder UI Beenden). Prüfen, dass sie nicht mehr läuft.
4. USB-UUID mit 'block info' prüfen, mit Mount aus 'mount' abgleichen.
   Im neuen Versionsordner als root:
     sh install-service.sh /mnt/MOUNT USB_UUID
   MOUNT und UUID durch die tatsächlichen Werte ersetzen.
   Registriert nur kleine Dateien im internen Flash; überschreibt keine
   bestehenden Dienstdateien. Keine Änderung von Firewall, Mounts oder Daten.
5. Dienst einschalten:
     /etc/init.d/fmhc enable
     /etc/init.d/fmhc start
     /etc/init.d/fmhc status
     logread -e fmhc
   Web-UI wie zuvor öffnen; Monitoring-Autostart verwendet gespeicherte
   gültige Einstellungen und braucht keine Anmeldung. SSH kann geschlossen werden.

SERVICE:
  /etc/init.d/fmhc stop     # wirklich beenden (UI-Beenden kann Respawn auslösen)
  /etc/init.d/fmhc start
  /etc/init.d/fmhc restart
  /etc/init.d/fmhc disable  # künftigen Boot-Autostart abschalten
Der Dienst wartet bis zu 120 Sekunden je Startversuch auf den zugeordneten
beschreibbaren ext4-Mount. procd: 3600s Schwelle, 15s Verzögerung, 3 Retries.
Nach ausgeschöpften Versuchen USB prüfen und Dienst manuell starten.
Keinen Stick im Schreibbetrieb herausziehen. Bei Mount-Verlust/-Wechsel
bleibt der Datenpfad an das ursprüngliche Verzeichnis gebunden, der Prozess
stoppt bei erkannten Änderungen. Hardware-I/O-Fehler können Datenverlust
verursachen. Reboot-Test erst nach Sicherung und ausdrücklicher Freigabe.

ROLLBACK:
  /etc/init.d/fmhc stop
  /etc/init.d/fmhc disable
Dann CP2 wie bisher manuell mit demselben Datenordner und Schlüssel starten.
Offline-Backup von Daten und separatem Schlüssel vor Wechsel empfohlen.

PASSWORT:
  Mindestlänge 15 entfernt. Nicht leer, gültiges UTF-8. Bestehende Passwörter
  bleiben unverändert. Lange eindeutige Passwörter empfohlen. HTTP nur im
  vertrauenswürdigen Heimnetz; keine WAN-Freigabe. PBKDF2 20.000 für neue
  Verifier, Legacy 600.000 weiterhin lesbar; Login-Sperre bleibt.
  Passwortreset nur bei gestopptem Dienst mit korrektem --data-dir.
