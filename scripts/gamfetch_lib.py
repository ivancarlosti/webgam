"""Helpers for the build-time GAM fetch (see gamfetch.py)."""

import hashlib
import json
import os
import re
import shutil
import subprocess
import sys
import tarfile
import urllib.request

USER_AGENT = "webgam-build"


def log(message):
    print(f"gamfetch: {message}", flush=True)


def fail(message):
    print(f"gamfetch: error: {message}", file=sys.stderr, flush=True)
    sys.exit(1)


def glibc_version():
    """Return the glibc version of the build host, e.g. '2.36'."""
    try:
        output = subprocess.run(
            ["ldd", "--version"], capture_output=True, text=True, check=True
        ).stdout
    except (OSError, subprocess.CalledProcessError) as error:
        fail(f"cannot run `ldd --version`: {error}")
    match = re.search(r"(\d+\.\d+)", output)
    if not match:
        fail(f"cannot parse the glibc version from {output!r}")
    return match.group(1)


def version_tuple(value):
    return tuple(int(part) for part in value.split("."))


def release_for(version, repo):
    url = f"https://api.github.com/repos/{repo}/releases/latest"
    if version and version != "latest":
        tag = version if version.startswith("v") else f"v{version}"
        url = f"https://api.github.com/repos/{repo}/releases/tags/{tag}"
    request = urllib.request.Request(
        url,
        headers={
            "Accept": "application/vnd.github+json",
            "User-Agent": USER_AGENT,
            "X-GitHub-Api-Version": "2022-11-28",
        },
    )
    try:
        with urllib.request.urlopen(request, timeout=60) as response:
            return json.load(response)
    except Exception as error:  # noqa: BLE001 - the message is what matters
        fail(f"cannot read {url}: {error}")


def select_asset(assets, arch, host_glibc):
    candidates = [
        asset
        for asset in assets
        if asset.get("name", "").startswith("gam-")
        and f"-linux-{arch}-" in asset.get("name", "")
    ]
    if not candidates:
        fail(f"the release has no Linux asset for {arch}")

    best = None
    for asset in candidates:
        match = re.search(r"glibc(\d+\.\d+)", asset["name"])
        if not match:
            continue
        if version_tuple(match.group(1)) > version_tuple(host_glibc):
            continue
        if best is None or version_tuple(match.group(1)) > version_tuple(
            re.search(r"glibc(\d+\.\d+)", best["name"]).group(1)
        ):
            best = asset
    if best is not None:
        return best
    for asset in candidates:
        if asset["name"].endswith("-legacy.tar.xz"):
            return asset
    fail(f"no asset works with glibc {host_glibc} on {arch}")


def download(asset, target):
    digest = asset.get("digest") or ""
    if not digest.startswith("sha256:"):
        fail(f"{asset['name']} has no sha256 digest; refusing an unverified binary")
    expected = digest.split(":", 1)[1].lower()
    # `browser_download_url` serves the bytes with a plain GET; the API `url`
    # returns JSON metadata unless `Accept: application/octet-stream` is set.
    url = asset.get("browser_download_url") or asset["url"]
    request = urllib.request.Request(url, headers={"User-Agent": USER_AGENT})
    hasher = hashlib.sha256()
    try:
        with urllib.request.urlopen(request, timeout=300) as response, open(target, "wb") as handle:
            while True:
                chunk = response.read(1 << 20)
                if not chunk:
                    break
                hasher.update(chunk)
                handle.write(chunk)
    except Exception as error:  # noqa: BLE001
        fail(f"cannot download {asset['name']}: {error}")
    actual = hasher.hexdigest()
    if actual != expected:
        fail(f"sha256 mismatch for {asset['name']}: expected {expected}, got {actual}")
    log(f"verified {asset['name']} ({actual})")
    return actual


def extract(archive, destination):
    os.makedirs(destination, exist_ok=True)
    with tarfile.open(archive, "r:xz") as bundle:
        for member in bundle.getmembers():
            name = os.path.normpath(member.name.replace("\\", "/"))
            if name.startswith("/") or name == ".." or name.startswith("../"):
                fail(f"archive entry {member.name!r} is not a relative path")
            parts = name.split("/", 1)
            if len(parts) < 2 or not parts[1]:
                continue
            relative = parts[1]
            target = os.path.join(destination, relative)
            if member.isdir():
                os.makedirs(target, exist_ok=True)
                continue
            if member.issym():
                link = member.linkname
                if os.path.isabs(link) or os.path.normpath(
                    os.path.join(os.path.dirname(relative), link)
                ).startswith(".."):
                    fail(f"symlink {member.name!r} escapes the archive root")
                os.makedirs(os.path.dirname(target), exist_ok=True)
                if os.path.lexists(target):
                    os.remove(target)
                os.symlink(link, target)
                continue
            if not member.isfile():
                continue
            os.makedirs(os.path.dirname(target), exist_ok=True)
            source = bundle.extractfile(member)
            if source is None:
                fail(f"cannot read {member.name!r}")
            with source, open(target, "wb") as handle:
                shutil.copyfileobj(source, handle)
            os.chmod(target, member.mode & 0o777 or 0o644)
    binary = os.path.join(destination, "gam")
    if not os.path.isfile(binary):
        fail("the archive does not contain a gam binary at its root")
    os.chmod(binary, 0o755)
    return binary
