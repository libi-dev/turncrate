"""Build and test the public demo using only generated, disposable transcripts."""

import argparse
import json
from pathlib import Path
import shutil
import subprocess
import tempfile

CASES = [
    ("08", "HTTP 429 on a double submit. How can we prevent it?", "Disable the submit button while a payment is pending."),
    ("09", "Why do we keep getting HTTP 429?", "Honor Retry-After before sending another request."),
    ("10", "HTTP 429 on webhook retries. Can the same event arrive twice?", "Store the event ID before acknowledging the webhook."),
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
        if number < 3:
            records[0][1]["cwd"] = ("/work/store", "/work/api")[number - 1]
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
        for project, day in [("/work/store", "08"), ("/work/api", "09"), ("unknown", "10")]:
            command = [str(binary), "find", "-progress", "-text", "HTTP 429", "-project", project, str(archive)]
            result = subprocess.run(command, text=True, capture_output=True, check=True)
            expected = next((logs / "2026/04" / day).glob("*.jsonl")).relative_to(logs).as_posix()
            size = sum(f.stat().st_size for f in logs.rglob("*.jsonl"))
            if result.stdout.strip() != expected or f"Verified 3/3 files  {size}/{size} bytes" not in result.stderr:
                raise RuntimeError("Project search or verification progress differs")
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
