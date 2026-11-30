#!/usr/bin/env python3
"""Fetch, verify and unpack a GAM release inside the Docker build.

GAM publishes one PyInstaller archive per architecture *and* per glibc level
(gam-<version>-linux-<arch>-glibc<X.Y>.tar.xz, plus a `legacy` build), each with a
sha256 digest in the GitHub releases API. This script picks the newest release,
the archive whose glibc requirement is satisfied by the build image (else the
legacy build), verifies the digest and smoke-tests `gam version` before the
image is allowed to ship.

The runtime updater (internal/gam) performs the same selection in Go.
"""

import argparse
import os
import platform
import re
import shutil
import subprocess
import tempfile

from gamfetch_lib import (
    download,
    extract,
    fail,
    glibc_version,
    log,
    release_for,
    select_asset,
)


def smoke_test(binary, workdir):
    """Run `gam version` once; the image must never ship a binary that cannot start."""
    config_dir = os.path.join(workdir, "cfg")
    home = os.path.join(workdir, "home")
    os.makedirs(config_dir, exist_ok=True)
    os.makedirs(home, exist_ok=True)
    with open(os.path.join(config_dir, "gam.cfg"), "w", encoding="utf-8") as handle:
        handle.write("[DEFAULT]\nno_update_check = true\nno_browser = true\n")
    env = {
        "PATH": os.environ.get("PATH", "/usr/bin:/bin"),
        "HOME": home,
        "GAMCFGDIR": config_dir,
        "PYTHONUNBUFFERED": "1",
        "TERM": "dumb",
    }
    try:
        result = subprocess.run(
            [binary, "version"],
            capture_output=True,
            text=True,
            timeout=600,
            env=env,
        )
    except (OSError, subprocess.TimeoutExpired) as error:
        fail(f"the new binary cannot run: {error}")
    if result.returncode != 0:
        fail(
            f"`gam version` exited {result.returncode}: "
            f"{result.stdout[-500:]} {result.stderr[-500:]}"
        )
    match = re.search(r"^GAM\s+([0-9][0-9A-Za-z.\-]*)", result.stdout, re.MULTILINE)
    if not match:
        fail(f"`gam version` did not report a version: {result.stdout[-500:]}")
    log(f"smoke test passed: GAM {match.group(1)}")
    return match.group(1)


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--version", default="latest")
    parser.add_argument("--repo", default="GAM-team/GAM")
    parser.add_argument("--dest", default="/opt/gam")
    args = parser.parse_args()

    machine = platform.machine()
    arch = {"x86_64": "x86_64", "amd64": "x86_64", "aarch64": "arm64", "arm64": "arm64"}.get(machine)
    if not arch:
        fail(f"unsupported architecture {machine}")

    host_glibc = glibc_version()
    release = release_for(args.version, args.repo)
    version = release.get("tag_name", "").lstrip("v")
    if not version:
        fail("the release has no tag")
    asset = select_asset(release.get("assets", []), arch, host_glibc)
    log(f"release {version}, host glibc {host_glibc}, asset {asset['name']}")

    workdir = tempfile.mkdtemp(prefix="gamfetch-")
    try:
        archive = os.path.join(workdir, "gam.tar.xz")
        digest = download(asset, archive)
        install_dir = os.path.join(args.dest, version)
        binary = extract(archive, install_dir)
        smoke_test(binary, workdir)
        with open(os.path.join(args.dest, "SHA256"), "w", encoding="utf-8") as handle:
            handle.write(digest + "\n")
        with open(os.path.join(install_dir, "VERSION"), "w", encoding="utf-8") as handle:
            handle.write(version + "\n")
        current = os.path.join(args.dest, "current")
        if os.path.lexists(current):
            os.remove(current)
        os.symlink(install_dir, current)
        log(f"installed GAM {version} at {install_dir}")
    finally:
        shutil.rmtree(workdir, ignore_errors=True)


if __name__ == "__main__":
    main()
