"""Exercise 4 KiB duplicate fields, archive search and recovery on a synthetic 226 MiB log."""
from base64 import b64encode
from hashlib import sha256
from pathlib import Path
from random import Random
from subprocess import check_output
from tempfile import TemporaryDirectory
from zipfile import ZIP_DEFLATED, ZipFile
import json
import sys


def digest(path):
    h = sha256()
    with path.open("rb") as stream:
        for chunk in iter(lambda: stream.read(1048576), b""):
            h.update(chunk)
    return h.hexdigest()


def main(exe):
    with TemporaryDirectory() as tmp:
        root = Path(tmp)
        source = root / "copy"
        source.mkdir()
        log = source / "feb-test.jsonl"
        size = 226 * 1024 * 1024
        rng = Random(300)
        with log.open("wb") as f:
            while f.tell() + 10000 < size:
                sample = b64encode(rng.randbytes(3072))
                f.write(b'{"type":"tool_result","content":"' + sample + b'","result":"' + sample + b'"}\n')
            prefix = b'{"message":"'
            suffix = b'","outcome":"checkout timeout"}\n'
            f.write(prefix + b"-" * (size - f.tell() - len(prefix) - len(suffix)) + suffix)
        assert log.stat().st_size == size
        ordinary = root / "ordinary.zip"
        with ZipFile(ordinary, "w", compression=ZIP_DEFLATED, compresslevel=6) as z:
            z.write(log, arcname=log.name)
        print("Plain ZIP bytes", ordinary.stat().st_size, flush=True)

        def run(*args):
            return check_output([exe, *args], cwd=root)

        scan = json.loads(run("scan", "-json", "copy"))
        pack = json.loads(run("pack", "-json", "-out", "test.zip", "copy"))
        assert scan == pack
        assert scan["archive_bytes"] == (root / "test.zip").stat().st_size
        run("verify", "-against", "copy", "test.zip")
        result = run("find", "-text", "checkout timeout", "test.zip")
        assert result.strip() == log.name.encode()
        run("restore", "-file", log.name, "-to", "single", "test.zip")
        assert digest(log) == digest(root / "single" / log.name)
        print(scan)
        print("Match at end of file found. Restored SHA-256", digest(log))


if __name__ == "__main__":
    if len(sys.argv) != 2:
        sys.exit("Usage: python tools/paired_fields.py PATH_TO_TURNCRATE")
    main(Path(sys.argv[1]).resolve())
