"""Portable README must document the actual qualified maintenance interface."""
import unittest

from package import portable_readme, zip_bytes
import io
import zipfile


class PortableReadmeContract(unittest.TestCase):
    def test_backup_restore_and_retention_in_packaged_readme(self):
        raw = portable_readme()
        with zipfile.ZipFile(io.BytesIO(zip_bytes({"README.md": raw}))) as z:
            text = z.read("README.md").decode("utf-8")
        for value in ("FRITZ!Mesh Health Center", "--history-backup", "--history-restore ",
                      "--history-restore-to", "Anwendung vollständig beenden",
                      "kein Überschreiben", "keine Retention während Backup/Restore",
                      "Kein Backup des Identitätsschlüssels", "nicht verschlüsselte",
                      "Aufbewahrung der V2-Rohdaten", "nächsten Start",
                      "Kein automatisches Löschen von Archivdaten",
                      "FMHC_HISTORY_MAINTENANCE=PASS"):
            with self.subTest(value=value):
                self.assertIn(value, text)

    def test_rights_notice_in_packaged_readme(self):
        text = portable_readme().decode("utf-8")
        self.assertIn("Rights reserved; no open-source license.", text)
        self.assertIn("See LICENSE and THIRD-PARTY-NOTICES.txt.", text)
        self.assertNotIn("PRIVATE-" + "USE.txt", text)
