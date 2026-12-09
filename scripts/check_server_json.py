"""Validate the MCP Registry manifest ``server.json``.

Fails on internal inconsistencies (name vs the Dockerfile ownership label,
version vs the image tag, non-OCI package). A difference from
``const Version`` in internal/mcpserver/server.go is only a warning: release
automation bumps that constant on ``main`` and does not touch ``server.json``,
so update it in a docs PR before publishing to the registry.

Usage: python3 scripts/check_server_json.py
"""

from __future__ import annotations

import json
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
LABEL = "io.modelcontextprotocol.server.name"


def check(root: Path) -> tuple[list[str], list[str]]:
    errors: list[str] = []
    warnings: list[str] = []
    data = json.loads((root / "server.json").read_text(encoding="utf-8"))
    name, version = data.get("name", ""), data.get("version", "")
    if not re.fullmatch(r"[A-Za-z0-9.-]+/[A-Za-z0-9._-]+", name):
        errors.append(f"invalid name: {name!r}")
    if not re.fullmatch(r"\d+\.\d+\.\d+", version):
        errors.append(f"version must be exact semver: {version!r}")
    packages = data.get("packages") or []
    if not packages:
        errors.append("no packages declared")
    for pkg in packages:
        if pkg.get("registryType") != "oci":
            errors.append(f"unsupported registryType: {pkg.get('registryType')!r}")
        if not str(pkg.get("identifier", "")).endswith(f":{version}"):
            errors.append(f"image tag does not match version {version}: {pkg.get('identifier')!r}")
        for env in pkg.get("environmentVariables", []):
            if env.get("isSecret") and "value" in env:
                errors.append(f"secret variable {env.get('name')} must not carry a value")
    dockerfile = (root / "Dockerfile").read_text(encoding="utf-8")
    match = re.search(re.escape(LABEL) + r'="([^"]+)"', dockerfile)
    if not match:
        errors.append(f"Dockerfile lacks the {LABEL} label")
    elif match.group(1) != name:
        errors.append(f"Dockerfile label {match.group(1)!r} != server.json name {name!r}")
    code = re.search(r'const Version = "([^"]+)"', (root / "internal/mcpserver/server.go").read_text(encoding="utf-8"))
    if code and code.group(1) != version:
        warnings.append(f"server.json {version} differs from code {code.group(1)}; update before registry publish")
    return errors, warnings


def main() -> int:
    errors, warnings = check(ROOT)
    for warning in warnings:
        print(f"::warning::{warning}")
    for error in errors:
        print(f"error: {error}", file=sys.stderr)
    if errors:
        return 1
    print("server.json is consistent.")
    return 0


if __name__ == "__main__":
    sys.exit(main())
