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
            "Eigenes Passwort verdeckt eingeben und wiederholen (mindestens 12 Zeichen). Alternativ --password mit Wert; dabei Vorsicht vor Prozessliste/Shell-Historie. "
            "Danach EXE starten und im Browser anmelden. fmhc.ini: LocalhostOnly=true, Port=8080; false für bewusst freigegebenen LAN-Zugriff. "
            "HTTP ist unverschlüsselt, nur in vertrauenswürdigem privatem Netz nutzen. Keine CA oder Basic Auth. "
            "Passwort ändern unter Einstellungen > Sicherheit, Passwort vergessen: beendetem FMHC --reset-password. Alte FMHC-Passwörter werden nicht übernommen; Mesh-Daten bleiben erhalten. "
            "Use only your own confirmed LAN devices; no configuration writes, service activation or reboot. "
            "Mesh-Telemetrie reads the confirmed master snapshot; explicitly started monitoring repeats the read. "
            "Additional peer channel-width reads require explicit opt-in and remain bounded. "
            "Health evaluation is experimental, not a confirmed health or recovery verdict. "
            "Dashboard 2.0: select a device or observed link in the topology, then drill down to metrics and history. Expert evidence is expandable. Default monitoring pause: 1 minute after each completed cycle; explicit start only. "
            "Discovery generates no throughput load; a separate explicitly confirmed bounded TCP experiment is available only for an already enabled local endpoint. "
            "FRITZ! device access: HTTPS with validated certificate or exact SHA-256 pin; automatic pin acceptance only after explicit risk consent, not independent identity verification. Device HTTP only without credentials. "
            "The private local evidence export may contain IP/MAC addresses and must not be shared. The sanitized report is separate. "
            "Close the application via its Beenden control. A browser tab alone does not stop the process. "
            "The tool is independent of the FRITZ! manufacturer; device support is not guaranteed. "
            "Private personal use only; see PRIVATE-USE.txt and THIRD-PARTY-NOTICES.txt.\n\n"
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
    env = dict(os.environ, GOTOOLCHAIN="local", GOTELEMETRY="off", GOOS="windows", GOARCH="amd64", CGO_ENABLED="0", GOPROXY="off", GOEXPERIMENT="", GOFLAGS="", GOAMD64="v1", GOWORK="off", GOENV="off")
    if cmd("go", "env", "GOVERSION", env=env).decode().strip() != GO:
        raise SystemExit("incorrect toolchain")
    require_own_module(cmd("go", "list", "-m", "-f", "{{.Path}} {{.Main}}", "all", env=env).decode())
    goroot = cmd("go", "env", "GOROOT", env=env).decode().strip()
    notices = collect_notices(goroot)
    notice_hashes = {name: sha(data) for name, data in notices.items()}
    source = cmd("git", "archive", "--format=zip", head)
    with zipfile.ZipFile(io.BytesIO(source)) as z:
        assert z.testzip() is None
        assert {"go.mod", "PRIVATE-USE.txt", "THIRD-PARTY-NOTICES.txt", "scripts/go_notices.py"} <= set(z.namelist())
    build_flags = ["-trimpath", "-buildvcs=false", "-ldflags", f"-s -w -buildid= -X main.version={version} -X main.commit={head}"]
    metadata = json.dumps({"version": version, "source_commit": head, "toolchain": GO, "goos": "windows", "goarch": "amd64", "cgo_enabled": False, "build_flags": build_flags, "goexperiment": "", "goamd64": "v1", "third_party_notices": notice_hashes, "usage_policy": "private_personal_use_only"}, indent=2, sort_keys=True).encode()+b"\n"
    readme = portable_readme()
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
            entries.update(notices)
            for name in ("PRIVATE-USE.txt", "THIRD-PARTY-NOTICES.txt"):
                entries[name] = (work / name).read_bytes()
            packaged = zip_bytes(entries)
            with zipfile.ZipFile(io.BytesIO(packaged)) as z:
                verify_notice_entries(z, notices)
                for name in ("PRIVATE-USE.txt", "THIRD-PARTY-NOTICES.txt"):
                    assert z.read(name) == entries[name]
            builds.append((data, packaged))
    if builds[0] != builds[1]:
        raise SystemExit("reproducibility failed: clean builds differ")
    out = Path(sys.argv[1]).resolve()
    out.mkdir(parents=True, exist_ok=True)
    names = {f"fritz-mesh-health-center-v{version}-windows-x64.zip": builds[0][1]}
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
