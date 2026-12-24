"""Offline Husky handoff. Only a trusted collector may supply the run envelope."""
import fcntl
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile

IMAGE = "sha256:9ba6d8cbebf0fb6546ae71f2a1c14f6ffd2fdab83af7fa5669734ef30ad48844"


def require(ok):
    if not ok:
        raise ValueError("source or action denied")


def execute(action, policy, payload):
    command = [sys.executable, "-I", Path(__file__).resolve().parents[1] / "evidence.py", action, policy]
    proc = subprocess.run(command, input=json.dumps(payload), text=True, capture_output=True, timeout=1250)
    if proc.returncode:
        raise RuntimeError("evidence job failed")
    return json.loads(proc.stdout)


def deliver(raw, envelope, grants, state, invoke=execute):
    require(len(raw) <= 512)
    ticket = json.loads(raw)
    require(isinstance(ticket, dict) and set(ticket) == {"job"} and re.fullmatch("[a-zA-Z0-9_-]{1,96}", ticket["job"]))
    grant = grants[ticket["job"]]
    require(grant["enabled"] is True and envelope == grant["source"])
    for key in ("workspace", "board", "line", "stage", "run", "step", "version"):
        require(isinstance(envelope[key], str) and envelope[key])
    require(envelope["image"] == IMAGE and envelope["status"] == "succeeded")
    action = grant["action"]
    if envelope["event"] == "test":
        require(action == "verify")
    else:
        require(envelope["event"] == "deployment.succeeded")
        require(action in ("release", "record", "end") and grant["proof"] == action)
    policy = Path(grant["policy"])
    require(policy.is_absolute() and policy.resolve() == policy)
    digest = hashlib.sha256(policy.read_bytes()).hexdigest()
    require(digest == grant["sha256"])
    key = hashlib.sha256(json.dumps([envelope, action], sort_keys=True).encode()).hexdigest()
    signature = hashlib.sha256(json.dumps(grant, sort_keys=True).encode()).hexdigest()
    state.mkdir(mode=0o700, parents=True, exist_ok=True)
    receipt = state / key
    with (state / (key + ".lock")).open("a") as lock:
        fcntl.flock(lock, fcntl.LOCK_EX)
        if receipt.exists():
            require(receipt.read_text() == signature)
            return "replayed"
        result = invoke(action, policy, grant.get("payload", {}))
        require(result["status"] == "complete")
        with tempfile.TemporaryDirectory(dir=state) as tmp:
            path = Path(tmp) / "receipt"
            path.write_text(signature)
            path.replace(receipt)
        return "complete"


if __name__ == "__main__":
    os.umask(0o077)
    try:
        _, source, registry, directory = sys.argv
        result = deliver(sys.stdin.buffer.read(513), json.loads(Path(source).read_bytes()),
                         json.loads(Path(registry).read_bytes()), Path(directory))
    except Exception:
        sys.exit("handoff refused or incomplete")
    print(json.dumps({"status": result}))
