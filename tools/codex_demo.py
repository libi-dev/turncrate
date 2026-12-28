"""Build and test the public demo using only generated, disposable transcripts."""

import argparse
import json
from pathlib import Path
import shutil
import subprocess
import tempfile

CASES = [
    ("08", "How can we stop a double submit?", "Disable the submit button while a payment is pending."),
    ("09", "Why do we keep getting HTTP 429?", "Honor Retry-After before sending another request."),
    ("10", "Can a webhook deliver the same event twice?", "Store the event ID before acknowledging the webhook."),
]


def populate(folder):
    for number, (day, prompt, answer) in enumerate(CASES, 1):
        date = f"2026-04-{day}"
        sid = f"019d60a0-0000-7000-8000-{number:012d}"
        path = folder / "2026" / "04" / day / f"rollout-{date}T10-00-00-{sid}.jsonl"
        path.parent.mkdir(parents=True)
        records = [
            ("session_meta", {"id": sid, "originator": "codex_cli_rs"}),
            ("event_msg", {"type": "user_message", "message": prompt}),
            ("event_msg", {"type": "agent_message", "message": answer}),
        ]
        lines = [json.dumps({"timestamp": f"{date}T10:00:0{i}.000Z", "type": kind, "payload": data})
                 for i, (kind, data) in enumerate(records)]
        path.write_bytes(("\n".join(lines) + "\n").encode())


def demo(binary, output):
    def cli(*args):
        return subprocess.check_output([str(binary), *args], text=True).strip()

    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp)
        logs, archive, restored = root / "sessions", root / "codex-demo.zip", root / "one"
        populate(logs)
        cli("pack", "-out", archive, logs)
        print(cli("verify", "-against", logs, archive))
        target = next((logs / "2026/04/09").glob("*.jsonl")).relative_to(logs).as_posix()
        hits = cli("find", "-text", "Retry-After", archive)
        if (hits != target or cli("find", "-text", "retry-after", archive)
                or len(cli("find", "-text", "event_msg", archive).splitlines()) != 3):
            raise RuntimeError("Unexpected search results")
        cli("restore", "-file", hits, "-to", restored, archive)
        if (list(restored.rglob("*.jsonl")) != [restored / target]
                or (restored / target).read_bytes() != (logs / target).read_bytes()):
            raise RuntimeError("Selective restore mismatch")
        print("One matching transcript restored byte for byte:", hits)
        if output:
            with output.open("xb") as f, archive.open("rb") as src:
                shutil.copyfileobj(src, f)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path)
    parser.add_argument("--write", type=Path, help="Save the verified archive to a new file")
    args = parser.parse_args()
    demo(args.binary.resolve(strict=True), args.write)
