"""Exercise the actual Linux executable exactly as a headless SSH PTY would."""
import base64
import errno
import hashlib
import hmac
import json
import os
import pty
import select
import shutil
import subprocess
import sys
import tempfile
import time
import unittest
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


def unique_fields(pairs):
    result = {}
    for key, value in pairs:
        assert key not in result, "duplicate auth state field"
        result[key] = value
    return result


def assert_password_state(raw, password, rejected_password):
    # A short password may occur by chance in the Base64 salt or verifier.
    # Validate the persisted contract and the actual KDF instead of searching
    # serialized random bytes for substrings.
    state = json.loads(raw, object_pairs_hook=unique_fields)
    assert isinstance(state, dict) and set(state) == {
        "version", "salt", "iterations", "verifier"
    }, "unexpected auth state fields"
    assert type(state["version"]) is int and state["version"] == 2
    assert type(state["iterations"]) is int and state["iterations"] == 20000
    salt, verifier = (base64.b64decode(state[key], validate=True)
                      for key in ("salt", "verifier"))
    assert len(salt) == len(verifier) == 32, "invalid auth state lengths"
    assert base64.b64encode(salt).decode("ascii") == state["salt"]
    assert base64.b64encode(verifier).decode("ascii") == state["verifier"]

    def derive(candidate):
        return hashlib.pbkdf2_hmac("sha256", candidate, salt,
                                   state["iterations"], dklen=32)

    assert hmac.compare_digest(derive(password), verifier), "password verifier mismatch"
    assert not hmac.compare_digest(derive(rejected_password), verifier), "old/wrong password accepted"
    return salt, verifier


class PasswordStateRegression(unittest.TestCase):
    # Fixed synthetic vector whose Base64 salt contains "xy".
    state = {
        "version": 2,
        "salt": "8yf5ZOpAPpIT/2aHp8QUBxypiQe26HA9SpskDk44R7E=",
        "iterations": 20000,
        "verifier": "cIsYVGNMqoX2wK3PcwFDyc4m25m8qiEwG4BEeRqNcVc=",
    }

    def test_valid_base64_contains_short_password(self):
        raw = json.dumps(self.state).encode()
        self.assertIn(b"xy", raw)  # The previous assertion always failed here.
        assert_password_state(raw, b"xy", b"old synthetic password")

    def test_wrong_password_is_rejected(self):
        with self.assertRaisesRegex(AssertionError, "password verifier mismatch"):
            assert_password_state(json.dumps(self.state).encode(), b"wrong", b"xy")

    def test_rejected_password_must_not_match(self):
        with self.assertRaisesRegex(AssertionError, "old/wrong password accepted"):
            assert_password_state(json.dumps(self.state).encode(), b"xy", b"xy")

    def test_invalid_state_is_rejected(self):
        for change in (
            {"password": "xy"}, {"version": 1}, {"version": 2.0},
            {"iterations": 600000}, {"iterations": 20000.0},
            {"salt": "not base64!"}, {"salt": "eHk="},
            {"verifier": "eHk="}, {"verifier": self.state["salt"]},
        ):
            with self.subTest(field=next(iter(change))):
                with self.assertRaises((AssertionError, ValueError)):
                    assert_password_state(json.dumps(self.state | change).encode(),
                                          b"xy", b"old synthetic password")
        with self.assertRaisesRegex(AssertionError, "duplicate auth state field"):
            assert_password_state(json.dumps(self.state).replace(
                '"version": 2', '"version": 2, "version": 2').encode(),
                b"xy", b"old synthetic password")


def main():
    with tempfile.TemporaryDirectory() as root:
        root = Path(root)
        binary = root / "fmhc"
        shutil.copy2(sys.argv[1], binary)
        data = root / "data"
        password = b"synthetic terminal password" * 50
        other = b"xy"
        assert interact(str(binary), ["--init-lan"], data, password, other) != 0
        assert not (data / "http-auth-v1" / "admin.json").exists()
        assert interact(str(binary), ["--init-lan"], data, password, password) == 0
        raw = (data / "http-auth-v1" / "admin.json").read_bytes()
        old_salt, old_verifier = assert_password_state(raw, password, other)
        assert interact(str(binary), ["--reset-password"], data, other, other) == 0
        updated = (data / "http-auth-v1" / "admin.json").read_bytes()
        new_salt, new_verifier = assert_password_state(updated, other, password)
        assert new_salt != old_salt and new_verifier != old_verifier, "auth state not replaced"
    print("FMHC_AUTH_INTERACTIVE_PTY=PASS")


if __name__ == "__main__":
    main()
