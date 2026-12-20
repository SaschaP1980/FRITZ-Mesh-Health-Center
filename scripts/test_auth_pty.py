"""Exercise the actual Linux executable exactly as a headless SSH PTY would."""
import errno
import os
import pty
import select
import shutil
import subprocess
import sys
import tempfile
import time
from pathlib import Path


def interact(binary, args, data, password, confirmation):
    master, slave = pty.openpty()
    child = subprocess.Popen([binary, *args, "--data-dir", str(data)],
                             stdin=slave, stdout=slave, stderr=slave)
    os.close(slave)
    output = bytearray()

    def read_until(marker):
        deadline = time.monotonic() + 15
        while marker not in output and time.monotonic() < deadline:
            if select.select([master], [], [], 0.1)[0]:
                output.extend(os.read(master, 4096))
        assert marker in output, "missing interactive prompt"

    try:
        read_until(b"Passwort: ")
        os.write(master, password + b"\n")
        read_until(b"Passwort wiederholen: ")
        os.write(master, confirmation + b"\n")
        status = child.wait(timeout=15)
        while select.select([master], [], [], 0.1)[0]:
            try:
                chunk = os.read(master, 4096)
                if not chunk:
                    break
                output.extend(chunk)
            except OSError as exc:
                if exc.errno != errno.EIO:
                    raise
                break
        assert password not in output and confirmation not in output, "password echoed"
        return status
    finally:
        os.close(master)
        if child.poll() is None:
            child.kill()
            child.wait()


def main():
    with tempfile.TemporaryDirectory() as root:
        root = Path(root)
        binary = root / "fmhc"
        shutil.copy2(sys.argv[1], binary)
        data = root / "data"
        password = b"synthetic terminal password" * 50
        other = b"synthetic different password"
        assert interact(str(binary), ["--init-lan"], data, password, other) != 0
        assert not (data / "http-auth-v1" / "admin.json").exists()
        assert interact(str(binary), ["--init-lan"], data, password, password) == 0
        raw = (data / "http-auth-v1" / "admin.json").read_bytes()
        assert password not in raw
        assert interact(str(binary), ["--reset-password"], data, other, other) == 0
        updated = (data / "http-auth-v1" / "admin.json").read_bytes()
        assert updated != raw and other not in updated
    print("FMHC_AUTH_INTERACTIVE_PTY=PASS")


if __name__ == "__main__":
    main()
