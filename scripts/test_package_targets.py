"""Cross-platform binary identity regression tests, no native Windows execution."""
import unittest
from package import verify_binary

class PackageTargets(unittest.TestCase):
    def test_platform_binary_separation(self):
        pe = bytearray(80)
        pe[:2] = b"MZ"
        pe[60:64] = (64).to_bytes(4, "little")
        pe[64:70] = b"PE\0\0\x64\x86"
        elf = bytearray(52)
        elf[:6] = b"\x7fELF\x01\x02"
        elf[18:20] = b"\x00\x08"
        verify_binary(pe, "windows-x64")
        verify_binary(elf, "openwrt-mips-softfloat")
        for data, target in [(pe, "openwrt-mips-softfloat"), (elf, "windows-x64"), (b"", "windows-x64"), (b"", "openwrt-mips-softfloat")]:
            with self.subTest(target=target), self.assertRaises(ValueError):
                verify_binary(data, target)
