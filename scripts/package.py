"""Build twice from the exact committed tree, validate and package Windows x64 and OpenWrt MIPS softfloat."""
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
from go_notices import GO, collect_notices, require_own_module, verify_notice_entries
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

def portable_readme():
    return ("FRITZ!Mesh Health Center - Windows x64\n\n"
            "Extract this ZIP. Vor dem ersten Start bei beendetem FMHC PowerShell im Programmordner öffnen: "
            r".\FRITZ-Mesh-Health-Center.exe --init-lan" "\n"
            "Eigenes Passwort verdeckt eingeben und wiederholen (nicht leer). Alternativ --password mit Wert; dabei Vorsicht vor Prozessliste/Shell-Historie. "
            "Danach EXE starten und im Browser anmelden. fmhc.ini: LocalhostOnly=true, Port=8080; false für bewusst freigegebenen LAN-Zugriff. "
            "HTTP ist unverschlüsselt, nur in vertrauenswürdigem privatem Netz nutzen. Keine CA oder Basic Auth. "
            "Passwort ändern unter Einstellungen > Sicherheit, Passwort vergessen: beendetem FMHC --reset-password. Alte FMHC-Passwörter werden nicht übernommen; Mesh-Daten bleiben erhalten. "
            "Use only your own confirmed LAN devices; no configuration writes, service activation or reboot. "
            "Mesh-Telemetrie reads the confirmed master snapshot; explicitly started monitoring repeats the read. "
            "Additional peer channel-width reads require explicit opt-in and remain bounded. "
            "Health evaluation is experimental, not a confirmed health or recovery verdict. "
            "Dashboard 2.0: select a device or observed link in the topology, then drill down to metrics and history. Expert evidence is expandable. Default monitoring pause: 1 minute after each completed cycle; automatic start with saved valid preferences. "
            "Discovery generates no throughput load; a separate explicitly confirmed bounded TCP experiment is available only for an already enabled local endpoint. "
            "FRITZ! device access: HTTPS with validated certificate or exact SHA-256 pin; automatic pin acceptance only after explicit risk consent, not independent identity verification. Device HTTP only without credentials. "
            "The private local evidence export may contain IP/MAC addresses and must not be shared. The sanitized report is separate. "
            "Close the application via its Beenden control. A browser tab alone does not stop the process. "
            "The tool is independent of the FRITZ! manufacturer; device support is not guaranteed. "
            "Rights reserved; no open-source license. See LICENSE and THIRD-PARTY-NOTICES.txt.\n\n"
            "History Engine 2.0 - Offline-Sicherung und Aufbewahrung\n\n"
            "Anwendung vollständig beenden. Im entpackten Programmordner PowerShell öffnen. "
            "Beispiel: Beide Zielordner dürfen noch nicht existieren; den Namen bei Wiederholung ändern.\n\n"
            r'.\FRITZ-Mesh-Health-Center.exe --history-backup "$env:USERPROFILE\FMHC-Backup-Test"' "\n"
            r'.\FRITZ-Mesh-Health-Center.exe --history-restore "$env:USERPROFILE\FMHC-Backup-Test" --history-restore-to "$env:USERPROFILE\FMHC-Restore-Test"' "\n\n"
            "Standardquelle: vorhandener lokaler Benutzer-Datenordner; optional --data-dir für eine andere absolute bestehende Backup-Quelle. "
            "Das Backup enthält V1, V2, Langzeitarchiv und optionale V2-Policy; Integrität wird geprüft. "
            "Nur neue Zielordner, kein Überschreiben, keine Retention während Backup/Restore. "
            "Restore ist eine isolierte Kopie, keine Übernahme in die laufende Anwendung. "
            "Kein Backup des Identitätsschlüssels, Profils, der Zugangsdaten, Trust-Konfiguration oder Aliasse. "
            "Ursprüngliches Profil separat geschützt erhalten; Backup enthält pseudonymisierte, nicht verschlüsselte Messdaten. "
            "Nur erfolgreicher Abschluss (FMHC_HISTORY_MAINTENANCE=PASS) qualifiziert die Sicherung. "
            "Bei Fehler unvollständiges Ziel nicht verwenden.\n\n"
            "Dashboard > Expertenansicht > Messverlauf > History Engine 2.0 > Aufbewahrung der V2-Rohdaten: bei gestopptem Monitoring laden und für den nächsten Start speichern. "
            "Aktive Grenzen ändern sich dabei nicht; kleinere Grenzen können nach Neustart Rohdaten erst nach verifizierter Archivierung entfernen. Vor Reduktion offline sichern. "
            "Kein automatisches Löschen von Archivdaten. Keine garantierte 365-Tage-Abdeckung. "
            "Automatische Backups, produktiver Restore, Archivrotation und Live-Abfragen sind noch nicht implementiert.\n").encode("utf-8")

TARGETS = {
    "windows-x64": ("windows", "amd64", "FRITZ-Mesh-Health-Center.exe", {"GOAMD64": "v1"}),
    "openwrt-mips-softfloat": ("linux", "mips", "fmhc", {"GOMIPS": "softfloat"}),
}

def verify_binary(data, target):
    if target == "windows-x64":
        if len(data) < 64 or data[:2] != b"MZ":
            raise ValueError("invalid Windows binary")
        offset = int.from_bytes(data[60:64], "little")
        if data[offset:offset+6] != b"PE\0\0\x64\x86":
            raise ValueError("not Windows x64")
    elif target == "openwrt-mips-softfloat":
        if len(data) < 52 or data[:6] != b"\x7fELF\x01\x02" or data[18:20] != b"\x00\x08":
            raise ValueError("not a big-endian ELF32 MIPS binary")
    else:
        raise ValueError("unknown target")

def main():
    if len(sys.argv) not in (2, 3) or (len(sys.argv) == 3 and sys.argv[2] not in TARGETS):
        raise SystemExit("usage: package.py OUTPUT_DIRECTORY [windows-x64|openwrt-mips-softfloat]")
    head = cmd("git", "rev-parse", "HEAD").decode().strip()
    if not re.fullmatch(r"[0-9a-f]{40}", head):
        raise SystemExit("source SHA invalid")
    if cmd("git", "status", "--porcelain").strip():
        raise SystemExit("worktree must be clean")
    version = (ROOT / "VERSION").read_text().strip()
    if not re.fullmatch(r"[0-9]+\.[0-9]+\.[0-9]+", version):
        raise SystemExit("version invalid")
    checkpoint_path = ROOT / "BUILD_CHECKPOINT"
    checkpoint = checkpoint_path.read_text().strip() if checkpoint_path.exists() else "0"
    if not re.fullmatch(r"[0-9]+", checkpoint):
        raise SystemExit("checkpoint invalid")
    names = {}
    targets = [sys.argv[2]] if len(sys.argv) == 3 else list(TARGETS)
    for target in targets:
        goos, goarch, binary, arch_env = TARGETS[target]
        env = dict(os.environ, GOTOOLCHAIN="local", GOTELEMETRY="off", GOOS=goos, GOARCH=goarch, CGO_ENABLED="0", GOPROXY="off", GOEXPERIMENT="", GOFLAGS="", GOWORK="off", GOENV="off")
        env.update(arch_env)
        if cmd("go", "env", "GOVERSION", env=env).decode().strip() != GO:
            raise SystemExit("incorrect toolchain")
        require_own_module(cmd("go", "list", "-m", "-f", "{{.Path}} {{.Main}}", "all", env=env).decode())
        notices = collect_notices(cmd("go", "env", "GOROOT", env=env).decode().strip())
        notice_hashes = {name: sha(data) for name, data in notices.items()}
        source = cmd("git", "archive", "--format=zip", head)
        with zipfile.ZipFile(io.BytesIO(source)) as z:
            assert z.testzip() is None
            assert {"go.mod", "LICENSE", "THIRD-PARTY-NOTICES.txt", "scripts/go_notices.py"} <= set(z.namelist())
        build_flags = ["-trimpath", "-buildvcs=false", "-ldflags", f"-s -w -buildid= -X main.version={version} -X main.commit={head} -X main.checkpoint={checkpoint}"]
        metadata = {"version": version, "checkpoint": int(checkpoint), "source_commit": head, "toolchain": GO, "goos": goos, "goarch": goarch, "cgo_enabled": False, "build_flags": build_flags, "goexperiment": "", "third_party_notices": notice_hashes, "usage_policy": "rights_reserved"}
        metadata.update({k.lower(): v for k, v in arch_env.items()})
        builds = []
        with tempfile.TemporaryDirectory() as temp:
            for i in range(2):
                work = Path(temp) / f"clean-{i}"
                work.mkdir()
                with zipfile.ZipFile(io.BytesIO(source)) as z:
                    z.extractall(work)
                exe = Path(temp) / f"build-{i}"
                build_env = dict(env, GOCACHE=str(Path(temp) / f"cache-{i}"))
                cmd("go", "build", *build_flags, "-o", str(exe), "./cmd/fmhc", cwd=work, env=build_env)
                data = exe.read_bytes()
                verify_binary(data, target)
                embedded = cmd("go", "version", "-m", str(exe), env=env).decode()
                for key, value in {"GOOS": goos, "GOARCH": goarch, "CGO_ENABLED": "0", **arch_env}.items():
                    if f"\tbuild\t{key}={value}\n" not in embedded:
                        raise SystemExit(f"binary metadata mismatch: {key}")
                entries = {binary: data, "CHANGELOG.md": (work/"CHANGELOG.md").read_bytes(),
                           "BUILD-INFO.json": json.dumps(metadata, indent=2, sort_keys=True).encode()+b"\n"}
                if target == "windows-x64":
                    entries["README.md"] = portable_readme()
                else:
                    for name in ("README-OpenWrt.txt", "fmhc.init", "fmhc-service", "install-service.sh"):
                        entries[name] = (work/"packaging/openwrt"/name).read_bytes()
                entries.update(notices)
                for name in ("LICENSE", "THIRD-PARTY-NOTICES.txt"):
                    entries[name] = (work / name).read_bytes()
                if target != "windows-x64":
                    entries["SHA256SUMS.txt"] = "".join(f"{sha(data)}  {name}\n" for name, data in sorted(entries.items())).encode("ascii")
                packaged = zip_bytes(entries)
                with zipfile.ZipFile(io.BytesIO(packaged)) as z:
                    verify_notice_entries(z, notices)
                    for name in ("LICENSE", "THIRD-PARTY-NOTICES.txt"):
                        assert z.read(name) == entries[name]
                builds.append((data, packaged))
        if builds[0] != builds[1]:
            raise SystemExit(f"reproducibility failed: {target} clean builds differ")
        names[f"fritz-mesh-health-center-v{version}-{target}.zip"] = builds[0][1]
        print(f"FMHC_TARGET_REPRODUCIBILITY=PASS {target}")
    out = Path(sys.argv[1]).resolve()
    out.mkdir(parents=True, exist_ok=True)
    if any(out.iterdir()):
        raise SystemExit("output directory must be empty")
    lines = []
    for name,data in sorted(names.items()):
        (out/name).write_bytes(data)
        lines.append(f"{sha(data)}  {name}")
        print(f"FMHC_ASSET {name} {len(data)} {sha(data)}")
    (out/"SHA256SUMS.txt").write_text("\n".join(lines)+"\n", encoding="ascii", newline="\n")
    for name, digest in sorted(notice_hashes.items()):
        print(f"FMHC_NOTICE {name} {digest}")
    print(f"FMHC_THIRD_PARTY_NOTICES=PASS count={len(notices)}")
    print("FMHC_REPRODUCIBILITY=PASS")
    print("FMHC_PACKAGE_VERIFICATION=PASS")

if __name__ == "__main__":
    main()
