"""Collect unchanged notices from the exact pinned Go distribution."""
import hashlib
from pathlib import Path

GO = "go1.27.5"
LICENSE_BLOB = "2a7cf70da6e498df9c11ab6a5eaa2ddd7af34da4"
PATENTS_BLOB = "733099041f84fa1e58611ab2e11af51c1f26d1d2"
# Source: https://github.com/golang/go/tree/go1.27.5
# Conservative coverage of the standard library vendor tree, not cmd/vendor.
EXPECTED = {"LICENSE": LICENSE_BLOB, "PATENTS": PATENTS_BLOB}
for module in ("crypto", "net", "sys", "text"):
    prefix = "src/vendor/golang.org/x/" + module + "/"
    EXPECTED[prefix + "LICENSE"] = LICENSE_BLOB
    EXPECTED[prefix + "PATENTS"] = PATENTS_BLOB


def git_blob(data):
    return hashlib.sha1(b"blob " + str(len(data)).encode("ascii") + b"\0" + data).hexdigest()


def collect_notices(goroot, expected=None):
    """Missing/changed notices or new vendor license paths block packaging."""
    root = Path(goroot)
    expected = EXPECTED if expected is None else expected
    vendor = root / "src/vendor"
    if not vendor.is_dir():
        raise ValueError("Go standard-library vendor tree unavailable")
    discovered = {
        p.relative_to(root).as_posix()
        for p in vendor.rglob("*")
        if p.is_file() and p.name.upper().split(".")[0] in
        {"LICENSE", "LICENCE", "PATENTS", "NOTICE", "COPYING", "COPYRIGHT"}
    }
    wanted = {p for p in expected if p.startswith("src/vendor/")}
    if discovered != wanted:
        raise ValueError("Go vendor notice inventory changed; review required")
    result = {}
    for rel, expected_blob in sorted(expected.items()):
        p = root / rel
        if not p.is_file() or p.is_symlink():
            raise ValueError("Missing or nonregular Go notice: " + rel)
        data = p.read_bytes()
        if git_blob(data) != expected_blob:
            raise ValueError("Go notice differs from pinned upstream blob: " + rel)
        result["licenses/go/" + rel] = data
    return result


def require_own_module(module_listing):
    if module_listing.strip() != "github.com/SaschaP1980/FRITZ-Mesh-Health-Center true":
        raise ValueError("Unexpected module dependency; review third-party licenses")


def verify_notice_entries(archive, expected):
    actual = {name for name in archive.namelist() if name.startswith("licenses/go/")}
    if actual != set(expected):
        raise ValueError("Package notice inventory mismatch")
    for name, data in expected.items():
        if archive.read(name) != data:
            raise ValueError("Package notice content mismatch: " + name)
    for name in ("PRIVATE-USE.txt", "THIRD-PARTY-NOTICES.txt"):
        if not archive.read(name).strip():
            raise ValueError("Missing private-use or third-party notice")
