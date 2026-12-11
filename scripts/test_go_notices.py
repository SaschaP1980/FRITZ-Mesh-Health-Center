import io
from pathlib import Path
import tempfile
import unittest
import zipfile

from go_notices import collect_notices, git_blob, require_own_module, verify_notice_entries


class GoNoticeTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)
        self.files = {"LICENSE": b"test license\n", "PATENTS": b"test patents\n",
                      "src/vendor/example/LICENSE": b"vendor license\n"}
        self.expected = {name: git_blob(data) for name, data in self.files.items()}
        for name, data in self.files.items():
            p = self.root / name
            p.parent.mkdir(parents=True, exist_ok=True)
            p.write_bytes(data)

    def test_exact_bytes(self):
        self.assertEqual(collect_notices(self.root, self.expected),
                         {"licenses/go/" + k: v for k, v in self.files.items()})

    def test_missing_notice(self):
        (self.root / "PATENTS").unlink()
        with self.assertRaises(ValueError):
            collect_notices(self.root, self.expected)

    def test_changed_notice(self):
        (self.root / "LICENSE").write_bytes(b"changed")
        with self.assertRaises(ValueError):
            collect_notices(self.root, self.expected)

    def test_unreviewed_vendor_notice(self):
        (self.root / "src/vendor/example/NOTICE").write_bytes(b"new")
        with self.assertRaises(ValueError):
            collect_notices(self.root, self.expected)

    def test_external_module_blocks(self):
        own = "github.com/SaschaP1980/FRITZ-Mesh-Health-Center true"
        require_own_module(own + "\n")
        with self.assertRaises(ValueError):
            require_own_module(own + "\nexample.com/new false")

    def test_zip_content_and_policy(self):
        expected = collect_notices(self.root, self.expected)
        for missing in ("", "PRIVATE-USE.txt", "licenses/go/LICENSE"):
            with self.subTest(missing=missing):
                buf = io.BytesIO()
                entries = dict(expected, **{"PRIVATE-USE.txt": b"private", "THIRD-PARTY-NOTICES.txt": b"notices"})
                if missing:
                    del entries[missing]
                with zipfile.ZipFile(buf, "w") as archive:
                    for name, data in entries.items():
                        archive.writestr(name, data)
                with zipfile.ZipFile(buf) as archive:
                    if missing:
                        with self.assertRaises((ValueError, KeyError)):
                            verify_notice_entries(archive, expected)
                    else:
                        verify_notice_entries(archive, expected)

    def test_zip_changed_notice(self):
        expected = collect_notices(self.root, self.expected)
        buf = io.BytesIO()
        with zipfile.ZipFile(buf, "w") as archive:
            for name, data in expected.items():
                archive.writestr(name, b"wrong" if name.endswith("/PATENTS") else data)
            archive.writestr("PRIVATE-USE.txt", b"private")
            archive.writestr("THIRD-PARTY-NOTICES.txt", b"notices")
        with zipfile.ZipFile(buf) as archive:
            with self.assertRaises(ValueError):
                verify_notice_entries(archive, expected)
