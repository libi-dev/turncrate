"""Benchmark synthetic JSONL files. Requires Python 3.9+ and the TurnCrate binary."""
from base64 import b64encode
from pathlib import Path
from random import Random
from subprocess import check_output
from tempfile import TemporaryDirectory
from zipfile import ZipFile, ZIP_DEFLATED
import json
import sys


def test(exe, case):
    with TemporaryDirectory() as tmp:
        root = Path(tmp)
        logs = root / "logs"
        logs.mkdir()
        rng = Random(124)
        blob = None
        for i in range(4):
            with (logs / f"run-{i}.jsonl").open("wb") as out:
                for j in range(6):
                    if case == "small":
                        out.write(f'{{"id":{i * 6 + j},"text":"hello"}}\n'.encode())
                        continue
                    if blob is None or case == "unique":
                        blob = b64encode(rng.randbytes(786432))
                    out.write(b'{"turn":%d,"url":"data:application/octet-stream;base64,' % (i * 6 + j))
                    out.write(blob)
                    out.write(b'"}\r\n')

        ordinary = root / "ordinary.zip"
        with ZipFile(ordinary, "w", compression=ZIP_DEFLATED, compresslevel=6) as z:
            for p in sorted(logs.iterdir()):
                z.write(p, arcname=p.name)
        archive = root / "turncrate.zip"
        restored = root / "restored"
        scan = json.loads(check_output([exe, "scan", "-json", logs]))
        pack = json.loads(check_output([exe, "pack", "-json", "-out", archive, logs]))
        assert scan == pack and scan["archive_bytes"] == archive.stat().st_size
        check_output([exe, "verify", "-against", logs, archive])
        check_output([exe, "restore", "-to", restored, archive])
        assert sorted(p.name for p in logs.iterdir()) == sorted(p.name for p in restored.iterdir())
        assert all(p.read_bytes() == (restored / p.name).read_bytes() for p in logs.iterdir())
        print(case, scan["source_bytes"], ordinary.stat().st_size, scan["archive_bytes"],
              scan["repeated_block_bytes"], "OK", sep="\t")


if __name__ == "__main__":
    if len(sys.argv) != 2:
        sys.exit("Usage: python tools/benchmark.py PATH_TO_TURNCRATE")
    print("case\tinput\tZIP\tTurnCrate\trepeated\trestore")
    for name in ("repeated", "unique", "small"):
        test(Path(sys.argv[1]).resolve(), name)
