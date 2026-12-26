"""Offline release input checks. Never source shell files or read runtime settings."""
import re
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]


def read(name):
    path = ROOT / name
    if not path.is_file() or not path.stat().st_size:
        sys.exit(f"Missing or empty: {name}")
    return path.read_text(encoding="utf-8")


def check():
    for script in ("release", "check", "smoke", "db", "versions", "backup", "restore", "systemd/install"):
        name = f"deploy/{script}.sh"
        result = subprocess.run(["bash", "--noprofile", "--norc", "-n"], input=read(name),
                                text=True, env={}, stderr=subprocess.DEVNULL)
        if result.returncode:
            sys.exit(f"Invalid Bash syntax: {name}")

    for name in ("deploy/restore.sql", "deploy/charlotte.env.example", "deploy/compose/.env.example",
                 "deploy/compose/versions.yaml", "deploy/systemd/charlotte.sysusers.conf",
                 "adapters/knowledge.py", "adapters/ci_bundle.py", "adapters/requirements.txt",
                 "web/package-lock.json", "go.sum", ".tool-versions", "LICENSE", "NOTICE"):
        read(name)

    for suffix, role in (("", "all"), ("-api", "api"), ("-worker@", "worker")):
        unit = read(f"deploy/systemd/charlotte{suffix}.service")
        if not re.search(rf"^ExecStart=.*?/charlotte {role}$", unit, re.M):
            sys.exit(f"Unexpected systemd command for {role}")

    versions = read("deploy/versions.sh")
    if not re.search(r"^RAGGLE_COMMIT=[0-9a-f]{40}$", versions, re.M):
        sys.exit("Expected pinned Raggle commit")
    compose = read("deploy/compose/compose.yaml")
    dockerfile = read("deploy/compose/Dockerfile")
    for key in ("POSTGRES", "FLYWAY", "CLAMAV", "PYTHON", "RUNTIME"):
        pins = re.findall(rf"^{key}_IMAGE=(.*)$", versions, re.M)
        source = dockerfile if key in ("PYTHON", "RUNTIME") else compose
        if len(pins) != 1 or not re.fullmatch(r"\S+@sha256:[0-9a-f]{64}", pins[0]):
            sys.exit(f"Expected one digest for {key}")
        if not re.search(r"^\s*(?:image:|FROM)\s+(?:&\S+\s+)?" + re.escape(pins[0]) + r"(?:\s|$)", source, re.M):
            sys.exit(f"Image mismatch for {key}")

    numbers = []
    for path in (ROOT / "db/migration").glob("V*.sql"):
        match = re.fullmatch(r"V([1-9][0-9]*)__.+\.sql", path.name)
        if not match or not path.stat().st_size:
            sys.exit("Invalid migration file")
        numbers.append(int(match[1]))
    if not numbers or sorted(numbers) != list(range(1, len(numbers) + 1)):
        sys.exit("Missing or duplicate migration")
    expected = ", ".join(f"'{n}'" for n in sorted(numbers))
    if f"= ARRAY[{expected}]" not in read("internal/platform/health.go"):
        sys.exit("Readiness schema list differs from migrations")
    print(f"Release inputs OK (V{len(numbers)}, 5 image pins, 3 systemd roles)")


if __name__ == "__main__":
    if len(sys.argv) != 1:
        sys.exit("Usage: python3 -I -B deploy/preflight.py")
    try:
        check()
    except (OSError, UnicodeError):
        sys.exit("Cannot read release inputs or run Bash")
