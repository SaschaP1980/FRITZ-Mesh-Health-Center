"""Prepare the exact stable-channel template from a native-qualified archive.

The protected signing job is manual. No archive is promoted merely because CI
created it. The catalog is published separately after verifying the signature.
"""
import datetime
import hashlib
import json
import pathlib
import re
import sys

def main():
    version, commit, dest = sys.argv[1:]
    if not re.fullmatch(r"[0-9]+\.[0-9]+\.[0-9]+", version) or not re.fullmatch(r"[a-f0-9]{40}", commit):
        raise SystemExit("invalid version or archive commit")
    root = pathlib.Path("versions") / ("v" + version)
    archive = json.loads((root / "BUILD-MANIFEST.json").read_text())
    if archive["version"] != version or archive["native_acceptance"] != "accepted" or archive["ci_status"] != "success (3/3)":
        raise SystemExit("native acceptance or CI gate not satisfied")
    target = "openwrt-mips-softfloat"
    filename = f"fritz-mesh-health-center-v{version}-{target}.zip"
    product, = (x for x in archive["products"] if x["target"] == target)
    path = root / filename
    with path.open("rb") as f:
        digest = hashlib.file_digest(f, "sha256").hexdigest()
    if product["file"] != filename or product["size"] != path.stat().st_size or product["sha256"] != digest:
        raise SystemExit("archived package does not match manifest")
    now = datetime.datetime.now(datetime.timezone.utc).replace(microsecond=0)
    template = dict(schema=1, product="FMHC", channel="stable", version=version,
                    checkpoint=archive["checkpoint"], source_commit=archive["source_commit"],
                    archive_commit=commit, target=target, size=product["size"], sha256=digest,
                    released_at=now.isoformat(), expires_at=(now + datetime.timedelta(days=30)).isoformat(),
                    min_updater="0.10.1", data_schema=1, notes=archive.get("release_notes", ""))
    pathlib.Path(dest).write_text(json.dumps(template), encoding="utf-8")

if __name__ == "__main__":
    main()
