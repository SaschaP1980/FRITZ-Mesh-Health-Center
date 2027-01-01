"""Offline qualification for the trusted signing preparation."""
import copy
import hashlib
import io
import json
import pathlib
import unittest
import zipfile

from prepare_update_manifest import REPO, TARGET, catalog_path, prepare


class FakeGitHub:
    branch = "work/FMHC-99"
    source = "a" * 40
    commit = "b" * 40
    version = "0.10.1"
    package = b"synthetic qualified package"

    def __init__(self):
        self.filename = f"fritz-mesh-health-center-v{self.version}-{TARGET}.zip"
        self.archive = dict(version=self.version, checkpoint=2, source_commit=self.source,
                            ci_run_id=10, ci_run_number=20, ci_status="success (3/3)",
                            native_acceptance="pending", products=[dict(target=TARGET,
                            file=self.filename, size=len(self.package),
                            sha256=hashlib.sha256(self.package).hexdigest(), artifact_id=30)])
        mem = io.BytesIO()
        with zipfile.ZipFile(mem, "w") as z:
            z.writestr(self.filename, self.package)
        self.wrapper = mem.getvalue()
        self.run = dict(head_sha=self.source, head_branch=self.branch, event="push",
                        conclusion="success", status="completed", path=".github/workflows/ci.yml",
                        repository={"full_name": REPO}, head_repository={"full_name": REPO},
                        run_number=20, run_attempt=1)
        self.jobs = {"total_count": 3, "jobs": [
            {"name": name, "conclusion": "success"} for name in
            ("test", "package (windows-x64)", "package (openwrt-mips-softfloat)")]}
        self.artifacts = {"artifacts": [dict(id=30, expired=False,
            name=f"fmhc-{TARGET}-{self.source}",
            digest="sha256:" + hashlib.sha256(self.wrapper).hexdigest())]}
        self.head = self.commit
        self.ci = (pathlib.Path(__file__).resolve().parents[1] / "tools/update-signing/trusted-ci.yml").read_bytes()
        self.ancestor = self.source

    def get(self, path, limit=None):
        if path.startswith("/branches/"):
            return {"commit": {"sha": self.head}}
        if path.startswith("/compare/"):
            return {"status": "ahead", "merge_base_commit": {"sha": self.ancestor}}
        if path == "/actions/runs/10":
            return copy.deepcopy(self.run)
        if path.startswith("/actions/runs/10/attempts/1/jobs"):
            return copy.deepcopy(self.jobs)
        if path.startswith("/actions/runs/10/artifacts"):
            return copy.deepcopy(self.artifacts)
        raise AssertionError(path)

    def file(self, commit, path, limit):
        if path.endswith("BUILD-MANIFEST.json"):
            return json.dumps(self.archive).encode()
        if path.endswith(self.filename):
            return self.package
        if path == ".github/workflows/ci.yml":
            return self.ci
        raise AssertionError(path)

    def artifact(self, ident):
        return self.wrapper


class SigningPreparationTest(unittest.TestCase):
    def make(self, fake, accepted=False):
        return prepare(fake, fake.branch, fake.version, fake.commit, accepted)

    def test_development(self):
        f = FakeGitHub()
        m, pkg, dest = self.make(f)
        self.assertEqual((m["channel"], m["branch"], m["checkpoint"]), ("development", f.branch, 2))
        self.assertEqual(pkg, f.package)
        self.assertEqual(dest, catalog_path(f.branch))

    def test_stable_requires_acceptance(self):
        f = FakeGitHub()
        f.branch = f.run["head_branch"] = "main"
        with self.assertRaises(ValueError):
            self.make(f)
        f.archive["native_acceptance"] = "accepted"
        with self.assertRaises(ValueError):
            self.make(f)
        self.assertEqual(self.make(f, True)[0]["channel"], "stable")

    def test_reject_mismatch(self):
        for mutation in (
            lambda f: setattr(f, "head", "c" * 40),
            lambda f: setattr(f, "ancestor", "c" * 40),
            lambda f: setattr(f, "ci", b"unreviewed workflow"),
            lambda f: f.run.update(head_branch="other"),
            lambda f: f.run.update(head_sha="c" * 40),
            lambda f: f.jobs["jobs"][0].update(conclusion="failure"),
            lambda f: f.artifacts["artifacts"][0].update(expired=True),
            lambda f: f.artifacts["artifacts"][0].update(digest="sha256:wrong"),
            lambda f: f.archive["products"][0].update(sha256="wrong"),
            lambda f: setattr(f, "wrapper", f.wrapper + b"tampered"),
        ):
            f = FakeGitHub()
            mutation(f)
            with self.assertRaises(ValueError):
                self.make(f)

    def test_branch_path(self):
        self.assertEqual(catalog_path("main"), "versions/update-channel/openwrt.json")
        self.assertNotEqual(catalog_path("feature/Änderung"), catalog_path("feature/änderung"))
        for name in ("../escape", "a//b", "foo/.bar", "https://evil", "x.lock", "@{x", "bad branch"):
            with self.assertRaises(ValueError):
                catalog_path(name)


if __name__ == "__main__":
    unittest.main()
