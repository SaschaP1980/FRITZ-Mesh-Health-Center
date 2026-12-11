"""Build twice from the exact committed tree, validate and package Windows x64."""
import hashlib
import io
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile
import zipfile

ROOT = Path(__file__).resolve().parents[1]
GO = "go1.27.5"
def cmd(*args, cwd=ROOT, env=None):
    return subprocess.check_output(args, cwd=cwd, env=env)
def sha(data):
    return hashlib.sha256(data).hexdigest()
def zip_bytes(entries):
    buf = io.BytesIO()
    with zipfile.ZipFile(buf, "w", compression=zipfile.ZIP_DEFLATED, compresslevel=9) as z:
        for name, data in sorted(entries.items()):
            info = zipfile.ZipInfo(name, (1980, 1, 1, 0, 0, 0))
            info.compress_type = zipfile.ZIP_DEFLATED
            info.external_attr = 0o100644 << 16
            z.writestr(info, data, compress_type=zipfile.ZIP_DEFLATED, compresslevel=9)
    result = buf.getvalue()
    with zipfile.ZipFile(io.BytesIO(result)) as z:
        assert z.testzip() is None
        assert z.namelist() == sorted(entries)
    return result

def main():
    if len(sys.argv) != 2:
        raise SystemExit("usage: package.py OUTPUT_DIRECTORY")
    head = cmd("git", "rev-parse", "HEAD").decode().strip()
    if not re.fullmatch(r"[0-9a-f]{40}", head):
        raise SystemExit("source SHA invalid")
    if cmd("git", "status", "--porcelain").strip():
        raise SystemExit("worktree must be clean")
    version = (ROOT / "VERSION").read_text().strip()
    if not re.fullmatch(r"[0-9]+\.[0-9]+\.[0-9]+", version):
        raise SystemExit("version invalid")
    env = dict(os.environ, GOTOOLCHAIN="local", GOTELEMETRY="off", GOOS="windows", GOARCH="amd64", CGO_ENABLED="0", GOPROXY="off")
    if cmd("go", "env", "GOVERSION", env=env).decode().strip() != GO:
        raise SystemExit("incorrect toolchain")
    source = cmd("git", "archive", "--format=zip", head)
    with zipfile.ZipFile(io.BytesIO(source)) as z:
        assert z.testzip() is None
        assert "go.mod" in z.namelist()
    build_flags = ["-trimpath", "-buildvcs=false", "-ldflags", f"-s -w -buildid= -X main.version={version} -X main.commit={head}"]
    metadata = json.dumps({"version": version, "source_commit": head, "toolchain": GO, "goos": "windows", "goarch": "amd64", "cgo_enabled": False, "build_flags": build_flags}, indent=2, sort_keys=True).encode()+b"\n"
    readme = ("FMHC Capability Explorer - Windows x64\n\n"
              "Extract this ZIP; start FRITZ-Mesh-Health-Center.exe. The local browser UI opens on loopback. "
              "Use only your own confirmed LAN devices; no configuration writes, service activation, reboot or throughput load test. "
              "HTTPS with validated certificate or independently verified SHA-256 pin; HTTP only without credentials. "
              "The private local evidence export may contain IP/MAC addresses and must not be shared. "
              "The sanitized report is separate. Close the application via its Beenden control. "
              "A browser tab alone does not stop the process. A local pseudonym key is retained in the user config directory. "
              "The tool is independent of the FRITZ! manufacturer; device support is not guaranteed.\n").encode()
    builds = []
    with tempfile.TemporaryDirectory() as temp:
        for i in range(2):
            work = Path(temp) / f"clean-{i}"
            work.mkdir()
            with zipfile.ZipFile(io.BytesIO(source)) as z:
                z.extractall(work)
            exe = Path(temp) / f"build-{i}.exe"
            build_env = dict(env, GOCACHE=str(Path(temp) / f"cache-{i}"))
            cmd("go", "build", *build_flags, "-o", str(exe), "./cmd/fmhc", cwd=work, env=build_env)
            data = exe.read_bytes()
            if data[:2] != b"MZ" or len(data)<64:
                raise SystemExit("invalid Windows binary")
            entries = {"FRITZ-Mesh-Health-Center.exe": data, "README.md": readme, "CHANGELOG.md": (work/"CHANGELOG.md").read_bytes(), "BUILD-INFO.json": metadata}
            builds.append((data, zip_bytes(entries)))
    if builds[0] != builds[1]:
        raise SystemExit("reproducibility failed: clean builds differ")
    out = Path(sys.argv[1]).resolve()
    out.mkdir(parents=True, exist_ok=True)
    names = {f"fritz-mesh-health-center-v{version}-windows-x64.zip": builds[0][1], f"fritz-mesh-health-center-v{version}-source.zip": source}
    lines = []
    for name,data in sorted(names.items()):
        (out/name).write_bytes(data)
        lines.append(f"{sha(data)}  {name}")
        print(f"FMHC_ASSET {name} {len(data)} {sha(data)}")
    (out/"SHA256SUMS.txt").write_text("\n".join(lines)+"\n", encoding="ascii", newline="\n")
    print("FMHC_REPRODUCIBILITY=PASS")
    print("FMHC_PACKAGE_VERIFICATION=PASS")

if __name__ == "__main__":
    main()
