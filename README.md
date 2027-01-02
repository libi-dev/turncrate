# TurnCrate

**Search your Codex CLI and Claude Code backups by project, phrase or session ID. Restore just the transcript you need.**

When a coding agent saves the same screenshot in a log over and over, a single session can outgrow the project. TurnCrate measures what a backup would take, stores identical blocks once across files and checks every restored byte. One offline CLI. No account, telemetry or runtime dependencies.

[**Download the CLI**](https://github.com/libi-dev/turncrate/releases/latest) · [Codex CLI tutorial](docs/codex-cli.md) · [Offline sample report](https://github.com/libi-dev/turncrate/releases/latest/download/turncrate-demo.html) · [Benchmarks](#when-does-it-help) · [Archive format](docs/format.md)

[![Featured on DevShelf](https://img.shields.io/badge/Featured%20on-DevShelf-blueviolet?style=flat-square&logo=googlechrome&logoColor=white)](https://devshelf.ritualdev.in/) [![GitGem](https://gitgem.org/api/badge/github/libi-dev/turncrate.svg)](https://gitgem.org/github/libi-dev/turncrate)

## Search by project in v0.2.0

Three sessions mention `HTTP 429`. Only one belongs to `/work/api`. [Try all three in your browser](https://libi-dev.github.io/turncrate/codex/) or [download the sample archive](https://libi-dev.github.io/turncrate/codex/codex-demo.zip) and leave it zipped.

```sh
./turncrate projects codex-demo.zip
./turncrate find -progress -project "/work/api" -text "HTTP 429" codex-demo.zip
```

The search returns the April 9 session where the fix used `Retry-After`. Switch to `-project unknown` to find the April 10 session with no recorded directory. Omit `-project` to search all three. On Windows, use `.\turncrate.exe` in place of `./turncrate`.

[![TurnCrate filtering three HTTP 429 sessions by project and verifying all three before download](docs/codex-preview.png)](https://libi-dev.github.io/turncrate/codex/)

**How filtering works.** `projects` prints a file count and the exact working directory recorded in each group. Use that spelling, including case and separators. Two worktrees with different directories stay separate. TurnCrate reads metadata from existing backups, so there's no need to repack. [Supported records and limits](docs/format.md#project-metadata) · [Codex CLI tutorial](docs/codex-cli.md)

**What progress means.** Add `-progress` to `projects`, `find`, `verify`, `pack` or `restore` to see verified files and logical bytes on stderr. Each search checks the entire archive, including files outside the filter. Matching paths appear on stdout only after every file passes. In the browser, downloads stay unavailable until the checks finish.

**Backups are unencrypted.** Keep archives, reports and project paths private. The demo runs locally on three synthetic transcripts.

## Start with a scan

Unzip the [release](https://github.com/libi-dev/turncrate/releases/latest) for your OS and CPU. Choose `amd64` for most Intel or AMD computers and `arm64` for Apple silicon or Windows on ARM. On macOS and Linux run `chmod +x ./turncrate` if needed. You can also build from source below.

Stop the program writing to the logs first. From a separate folder with the binary, pick **one** source directory. The paths below are examples. Use the folder that actually contains your session files.

**macOS and Linux**

```sh
logs="$HOME/.claude/projects"
# For Codex, use logs="$HOME/.codex/sessions"
./turncrate scan -report usage.html "$logs"
```

**Windows PowerShell**

```powershell
$logs = "$HOME\.claude\projects"
# For Codex, use $logs = "$HOME\.codex\sessions"
.\turncrate.exe scan -report usage.html "$logs"
```

Open `usage.html` in a browser. [Preview a sample report](docs/preview.png). The scan compresses into a byte counter, so it can take time on a large folder. It writes only the requested report. Skip `-report` for terminal output alone. To try the UI without touching your logs, run `./turncrate demo -report sample.html`.

## Back up and find an old conversation

Run these in the same shell. The commands also work in PowerShell with `.\turncrate.exe` in place of `./turncrate`. Use a new archive name in an existing, private directory outside the logs. If the source disk is nearly full, choose another drive for the archive.

```sh
./turncrate pack -out sessions.zip "$logs"
./turncrate verify -against "$logs" sessions.zip
./turncrate find -text "checkout timeout" sessions.zip
./turncrate list sessions.zip
```

`pack` reopens the archive, rebuilds each file in memory one block at a time and verifies its SHA-256 digest. `verify -against` also checks the current selection for added, missing and changed files. Run a plain `verify sessions.zip` to check the archive later without the source.

`find` checks every file for an exact, case-sensitive string in its path or raw bytes. It prints matching relative paths only. Try a session ID from your prompt history or a distinctive function name. A match can be a reference in a different transcript. Use a non-sensitive query since your shell may retain it.

Copy one path from `find` or `list` for a selective restore. Use forward slashes even on Windows.

```sh
./turncrate restore -file "project/session-id.jsonl" -to one-session sessions.zip
# Or restore all selected files and independently check the result
./turncrate restore -to recovered sessions.zip
./turncrate verify -against recovered sessions.zip
```

**Originals stay in place.** TurnCrate never deletes, relocates or edits live logs. A backup takes additional space. It cannot bring back expired files, redirect an app to a new drive or guarantee a restored conversation appears in an app's history. Test a restore and keep an independent copy of important work.

## When does it help?

A screenshot saved repeatedly with a different timestamp can still have the same encoded bytes. TurnCrate isolates long runs of base64-like characters, splits them into blocks of up to 1 MiB and reuses exact matches across the whole archive. This works on a single huge line, including incomplete JSON. Long strings can also be plain text or other attachments.

Here are four synthetic workloads measured on Windows with v0.1.1. The first three use four JSONL files with six messages each. The first two contain 1 MiB of base64 per message. The comparison uses Python ZIP Deflate at level 6. Sizes are bytes.

| Input | Original | Ordinary ZIP | TurnCrate | Restored bytes |
| --- | ---: | ---: | ---: | :---: |
| Same payload 24 times | 25,167,230 | 19,064,749 | **798,846** | Match |
| 24 unique payloads | 25,167,230 | 19,064,341 | **18,969,531** | Match |
| Tiny text messages | 590 | **594** | 1,616 | Match |
| Paired 4 KiB fields in one log | 236,978,176 | 90,811,316 | **90,228,217** | Match |

The first case deliberately favors deduplication. Real screenshots often differ. For small, text-only backups a plain ZIP may be simpler and smaller. Run `scan` on your own data before deciding. The interactive demo and sample report use separate synthetic data.

**What if the same tool output appears twice in a message?** In the last case, each record pairs two copies of a random 4 KiB value. These are below the 8 KiB threshold for separating long strings. Deflate can still compress nearby repeats. Switching from its fastest setting in v0.1.0 to level 3 in v0.1.1 took this archive from 158.1 MiB to 86.0 MiB, with more CPU work. The report counts this saving under compression.

## What gets saved?

- By default, only regular files ending in `.jsonl` are selected recursively. The report counts other files separately. Use `-all` on **both** scan and pack to include regular sidecar files in a dedicated session folder. Review the scope first. It can include secrets.
- Links, special files and `.git` entries are skipped. File contents and relative paths are preserved. Empty directories, timestamps, permissions and system metadata are omitted. Keep separate backups of any app databases or settings you need.
- The archive is a ZIP of blocks and a manifest. Use `restore` to reconstruct files. Standard unzip exposes those parts. See [the format and limits](docs/format.md).
- **Archives are unencrypted.** Logs may contain proprietary code, credentials and personal data. Reports include relative paths and sizes. Keep both private. For totals without names, use `scan -json`. Avoid posting output from `list` or `find` publicly.

## Build and test

Go 1.25 or later. The optional benchmark uses Python 3.9+ and disposable generated files.

```sh
git clone https://github.com/libi-dev/turncrate.git
cd turncrate
go test ./...
go vet ./...
go build -trimpath .
python3 tools/benchmark.py ./turncrate
```

On Windows, use `python tools/benchmark.py .\turncrate.exe`. All command flags go before the input path. Run `./turncrate help` for the full list.

To reproduce the 226 MiB case, run `python3 tools/paired_fields.py ./turncrate` with about 700 MiB of temporary space available. The script also searches for a phrase at the very end and verifies a selective restore.

[Report a bug](https://github.com/libi-dev/turncrate/issues) with your OS, version and a synthetic example. Please leave real session data out of issues. If TurnCrate helps you keep a conversation you care about, a GitHub star helps others find it.

[MIT license](LICENSE)
