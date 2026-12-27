"""Offline ZIP selection contract; never uses SSH or real deployment data."""
import hashlib
import json
from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest
import zipfile

ROOT = Path(__file__).resolve().parents[1]


@unittest.skipUnless(shutil.which('pwsh'), 'PowerShell unavailable')
class DeploymentPackageTest(unittest.TestCase):
    def package(self, path, corrupt=False):
        binary = bytearray(52)
        binary[:6] = b'\x7fELF\x01\x02'
        binary[19] = 8
        files = {name: b'fixture' for name in ('fmhc.init', 'fmhc-service', 'install-service.sh', 'README-OpenWrt.txt', 'CHANGELOG.md', 'LICENSE', 'THIRD-PARTY-NOTICES.txt', 'licenses/go/LICENSE')}
        files['fmhc'] = bytes(binary)
        files['BUILD-INFO.json'] = json.dumps(dict(version='0.9.8', checkpoint=1, source_commit='a'*40, goos='linux', goarch='mips', gomips='softfloat', cgo_enabled=False)).encode()
        files['SHA256SUMS.txt'] = ''.join(f'{hashlib.sha256(data).hexdigest()}  {name}\n' for name, data in files.items()).encode()
        if corrupt:
            files['fmhc'] += b'corrupt'
        with zipfile.ZipFile(path, 'w') as archive:
            for name, data in files.items():
                archive.writestr(name, data)

    def run_validation(self, base, *args):
        return subprocess.run(['pwsh', '-NoProfile', '-NonInteractive', '-File', str(ROOT/'scripts/Install-FMHC.ps1'), '-Base', str(base), '-ValidateOnly', *args], capture_output=True, text=True, timeout=30)

    def test_select_latest_and_reject_corruption(self):
        with tempfile.TemporaryDirectory() as tmp:
            base = Path(tmp)
            packages = base/'Paket'
            packages.mkdir()
            (packages/'fritz-v0.9.6.zip').write_bytes(b'old invalid archive')
            good = packages/'fritz-v0.9.8.zip'
            self.package(good)
            result = self.run_validation(base)
            self.assertEqual(result.returncode, 0, result.stdout+result.stderr)
            self.assertIn('VALIDATION_ONLY_PASS', result.stdout)
            outer = base/'wrapper.zip'
            with zipfile.ZipFile(outer, 'w') as archive:
                archive.write(good, good.name)
            result = self.run_validation(base, '-Package', str(outer))
            self.assertEqual(result.returncode, 0, result.stdout+result.stderr)
            self.package(good, corrupt=True)
            result = self.run_validation(base)
            self.assertNotEqual(result.returncode, 0, result.stdout+result.stderr)
            self.assertNotIn('VALIDATION_ONLY_PASS', result.stdout)


if __name__ == '__main__':
    unittest.main()
