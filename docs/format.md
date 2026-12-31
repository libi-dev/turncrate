# Reading a TurnCrate archive

A TurnCrate v1 archive is a standard ZIP container with Deflate compression. It contains one UTF-8 JSON manifest named `turncrate.json` and one member per distinct block, named `blocks/<lowercase SHA-256 hex>`. All paths inside the manifest use forward slashes.

The format is designed so a future reader only needs a ZIP library, JSON and SHA-256. **Use trusted archives.** Checksums detect content mismatches. Anyone who can rewrite an archive can replace its manifest and checksums. Store a separate trusted copy of your backups.

## Reconstructing a file

1. Read the manifest and check that `format` is `turncrate/1`. `all_files` records which selection to compare later. The manifest also records `excluded_files`, `excluded_bytes` and `skipped`.
2. Each entry in `files` has a relative `path`, a length in `bytes`, a file `sha256` and an ordered array of `blocks`. Empty files have an empty array. Repeated IDs must be read each time.
3. For each ID, decompress its ZIP member and check that the SHA-256 digest matches the ID. Concatenate the original bytes in order, including any invalid UTF-8, carriage returns and incomplete lines.
4. Check the final length and file digest. Reject unsafe or duplicate paths. Restore into a fresh directory, creating files exclusively. Never treat a manifest path as a shell command.

This standalone Python example checks the first file of a trusted archive without extracting anything. It also works if the original CLI is unavailable.

```python
import hashlib
import json
import zipfile

with zipfile.ZipFile("sessions.zip") as z:
    index = json.loads(z.read("turncrate.json"))
    assert index["format"] == "turncrate/1"
    file = index["files"][0]
    h = hashlib.sha256()
    length = 0
    for block_id in file["blocks"]:
        chunk = z.read("blocks/" + block_id)
        assert hashlib.sha256(chunk).hexdigest() == block_id
        h.update(chunk)
        length += len(chunk)
    assert length == file["bytes"] and h.hexdigest() == file["sha256"]
    print("Verified", length, "bytes")
```

## Storage measurements

TurnCrate starts a new block at each run of 8,192 or more ASCII letters, digits or characters from `+/=_-`. It ends that sequence when it reaches a different character. Each block is at most 1 MiB. No text is parsed or normalized.

- `large` counts bytes in long runs. Arbitrary text and binary files can also contain such runs.
- `repeated` counts bytes whose block appeared earlier in traversal order. The first copy pays the storage cost, so changing file order can redistribute per-file savings. This count can overlap with `large`.
- The archive size includes the manifest and ZIP overhead. A scan runs the full compressor against a counter. Identical inputs and options with the same version should produce the measured size.

## Operating limits

An archive supports up to 512 GiB of selected data, 100,000 files, 720,000 block references and a 64 MiB uncompressed manifest. Split larger collections by folder. Streaming bounds the file buffer, while the index and ZIP directory grow with the number of blocks and files. Search decompresses every logical file and does not maintain a plaintext search index.

Names must be portable UTF-8 paths of up to 4,096 bytes with components up to 255 bytes. Reserved Windows names, control characters, unsafe path components and case-insensitive file collisions are rejected. The destination filesystem may impose additional limits. Choose a new output on a trusted local filesystem with room for the full restore.

TurnCrate compares file identities, sizes, modification times and file lists during packing. These checks cannot make a live folder an atomic snapshot. Stop writers before scanning or packing. A failed restore may leave an incomplete new directory. Use a fresh destination for a retry. When moving archives between machines, run `verify` on the copy.

## Project metadata

Project filtering reads records during verification. It adds no index or new fields to the archive. The archived filename and the directory where you run TurnCrate play no role in identifying the project.

| Transcript | Recorded directory |
| --- | --- |
| Codex CLI | `payload.cwd` on a `session_meta` record |
| Claude Code | Top-level `cwd` on a `user`, `assistant`, `system` or `progress` record |

Comparison is exact and case-sensitive, including separators and trailing slashes. `unknown` is reserved for files with no usable recorded directory or conflicting directories. Each file belongs to one group, even if it contains multiple sessions. Directory strings are labels only. TurnCrate never opens them.

To bound memory, the metadata reader skips malformed JSON, lines larger than 1 MiB and directory values over 4,096 bytes, blank values or values with control characters. A later readable record can still supply a directory. Literal search and digest verification still cover the full file. Use an unfiltered search when working with another log format.

The progress counter counts each verified block at its logical size, including repeated references. The final block of a file counts only once the whole-file digest matches. The file total includes empty files. For `pack` and `restore`, the counters measure the archive verification phase. For `verify -against`, the source comparison follows that phase.
