"""Prepare signed catalog input from exact, qualified CI artifacts.

Run only from trusted main. Candidate files are never imported or executed.
"""
import base64
import datetime
import hashlib
import io
import json
import os
import pathlib
import re
import sys
import urllib.error
import urllib.parse
import urllib.request
import zipfile

REPO = "SaschaP1980/FRITZ-Mesh-Health-Center"
ROOT = "https://api.github.com/repos/" + REPO
TARGET = "openwrt-mips-softfloat"
LIMIT = 32 << 20
SHA = re.compile(r"[a-f0-9]{40}")
VERSION = re.compile(r"(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})")


def require(ok, message):
    if not ok:
        raise ValueError(message)


def catalog_path(branch):
    require(branch and branch != "@" and len(branch.encode()) <= 1024
            and not branch.startswith("-") and ".." not in branch and "@{" not in branch
            and not branch.endswith(".")
            and all(ord(c) > 32 and ord(c) != 127 and c not in "~^:?*[\\" for c in branch)
            and all(p and not p.startswith(".") and not p.endswith(".lock")
                    for p in branch.split("/")), "invalid branch")
    prefix = "versions/update-channel/"
    if branch != "main":
        prefix += "development/" + hashlib.sha256(branch.encode()).hexdigest() + "/"
    return prefix + "openwrt.json"


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *args, **kwargs):
        return None


class GitHub:
    def __init__(self, token):
        require(bool(token), "GitHub token missing")
        self.headers = {"Authorization": "Bearer " + token,
                        "Accept": "application/vnd.github+json",
                        "X-GitHub-Api-Version": "2022-11-28",
                        "User-Agent": "FMHC-update-signing"}
        self.opener = urllib.request.build_opener(NoRedirect())

    def read(self, url, headers, limit):
        with self.opener.open(urllib.request.Request(url, headers=headers), timeout=60) as response:
            data = response.read(limit + 1)
        require(len(data) <= limit, "response too large")
        return data

    def get(self, path, limit=2 << 20):
        return json.loads(self.read(ROOT + path, self.headers, limit))

    def file(self, commit, path, limit):
        meta = json.loads(self.read(ROOT + "/contents/" + path + "?ref=" + commit,
                                    {**self.headers, "Accept": "application/vnd.github.object+json"},
                                    limit * 2 + 4096))
        require(meta["type"] == "file" and 0 < meta["size"] <= limit
                and SHA.fullmatch(meta["sha"]), "archive file invalid")
        blob = self.get("/git/blobs/" + meta["sha"], limit * 2 + 4096)
        require(blob["encoding"] == "base64" and blob["sha"] == meta["sha"], "blob invalid")
        raw = base64.b64decode("".join(blob["content"].split()), validate=True)
        require(len(raw) == meta["size"] and hashlib.sha1(
            b"blob " + str(len(raw)).encode() + b"\0" + raw).hexdigest() == meta["sha"], "blob integrity failed")
        return raw

    def artifact(self, ident):
        path = ROOT + f"/actions/artifacts/{ident}/zip"
        try:
            return self.read(path, self.headers, LIMIT + (1 << 20))
        except urllib.error.HTTPError as error:
            require(error.code == 302, "artifact download unavailable")
            url = error.headers.get("Location", "")
        dest = urllib.parse.urlsplit(url)
        require(dest.scheme == "https" and dest.hostname and not dest.username
                and not dest.password, "artifact redirect invalid")
        # No authorization header crosses the redirect; no further redirects.
        return self.read(url, {"User-Agent": "FMHC-update-signing"}, LIMIT + (1 << 20))


def prepare(api, branch, version, commit, native_accepted):
    dest = catalog_path(branch)
    require(VERSION.fullmatch(version) and SHA.fullmatch(commit), "invalid version or archive commit")
    head = api.get("/branches/" + urllib.parse.quote(branch, safe=""))
    require(head["commit"]["sha"] == commit, "archive commit is not selected branch head")
    root = "versions/v" + version + "/"
    archive = json.loads(api.file(commit, root + "BUILD-MANIFEST.json", 64 << 10))
    require(archive["version"] == version and type(archive["checkpoint"]) is int
            and archive["checkpoint"] >= 1 and archive["ci_status"] == "success (3/3)",
            "archive version or CI status invalid")
    require(archive["native_acceptance"] in ("pending", "accepted"), "archive acceptance invalid")
    if branch == "main":
        require(native_accepted and archive["native_acceptance"] == "accepted", "native acceptance required for stable")
    source = archive["source_commit"]
    require(SHA.fullmatch(source), "invalid source commit")
    compare = api.get(f"/compare/{source}...{commit}", 16 << 20)
    require(compare["status"] in ("ahead", "identical") and
            compare["merge_base_commit"]["sha"] == source, "source is not ancestor of archive")
    # Require the exact reviewed CI definition from the trusted signing checkout.
    require(api.file(source, ".github/workflows/ci.yml", 128 << 10) ==
            pathlib.Path("tools/update-signing/trusted-ci.yml").read_bytes(), "candidate CI differs from trusted CI")
    run_id = archive["ci_run_id"]
    require(type(run_id) is int and run_id > 0, "invalid CI run ID")
    run = api.get(f"/actions/runs/{run_id}")
    require(run["head_sha"] == source and run["head_branch"] == branch
            and run["event"] == "push" and run["conclusion"] == "success"
            and run["status"] == "completed" and run["path"] == ".github/workflows/ci.yml"
            and run["repository"]["full_name"] == REPO
            and run["head_repository"]["full_name"] == REPO
            and run["run_number"] == archive["ci_run_number"], "CI identity or status invalid")
    jobs = api.get(f"/actions/runs/{run_id}/attempts/{run['run_attempt']}/jobs?per_page=100")
    require(jobs["total_count"] == 3 and
            {j["name"] for j in jobs["jobs"]} == {"test", "package (windows-x64)", "package (openwrt-mips-softfloat)"}
            and all(j["conclusion"] == "success" for j in jobs["jobs"]), "CI jobs not qualified")
    filename = f"fritz-mesh-health-center-v{version}-{TARGET}.zip"
    product, = (x for x in archive["products"] if x["target"] == TARGET)
    package = api.file(commit, root + filename, LIMIT)
    digest = hashlib.sha256(package).hexdigest()
    require(product["file"] == filename and product["size"] == len(package)
            and product["sha256"] == digest, "archived package does not match manifest")
    ident = product["artifact_id"]
    require(type(ident) is int and ident > 0, "invalid artifact ID")
    artifacts = api.get(f"/actions/runs/{run_id}/artifacts?per_page=100")
    artifact, = (a for a in artifacts["artifacts"] if a["id"] == ident)
    require(not artifact["expired"] and artifact["name"] == f"fmhc-{TARGET}-{source}",
            "artifact is expired or has wrong identity")
    wrapper = api.artifact(ident)
    require(artifact["digest"] == "sha256:" + hashlib.sha256(wrapper).hexdigest(),
            "CI artifact digest mismatch")
    with zipfile.ZipFile(io.BytesIO(wrapper)) as z:
        entry, = z.infolist()
        require(entry.filename == filename and entry.file_size == len(package)
                and not entry.is_dir(), "unexpected CI artifact contents")
        require(z.read(entry) == package, "archive differs from original CI package")
    now = datetime.datetime.now(datetime.timezone.utc).replace(microsecond=0)
    template = dict(schema=1, product="FMHC", channel="stable" if branch == "main" else "development",
                    branch=branch, version=version, checkpoint=archive["checkpoint"],
                    source_commit=source, archive_commit=commit, target=TARGET, size=len(package),
                    sha256=digest, released_at=now.isoformat(),
                    expires_at=(now + datetime.timedelta(days=30)).isoformat(),
                    min_updater="0.10.1", data_schema=1, notes=archive.get("release_notes", ""))
    return template, package, dest


def main():
    branch, version, commit, native_accepted, output = sys.argv[1:]
    api = GitHub(os.environ.get("GH_TOKEN"))
    template, package, dest = prepare(api, branch, version, commit, native_accepted == "true")
    output = pathlib.Path(output)
    (output / "unsigned.json").write_text(json.dumps(template), encoding="utf-8")
    (output / "package.zip").write_bytes(package)
    (output / "catalog-path.txt").write_text(dest + "\n", encoding="utf-8")
    print("Verified original CI artifact and archive; catalog path:", dest)


if __name__ == "__main__":
    try:
        main()
    except Exception as error:
        # Never print arbitrary exception data (e.g. signed download URLs).
        print("Manifest preparation failed:", type(error).__name__, file=sys.stderr)
        sys.exit(1)
