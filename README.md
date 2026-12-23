# TurnCrate

**Archive Claude Code and Codex sessions. Find a conversation months later by a phrase or session ID.**

When a coding agent saves the same screenshot in a log over and over, a single session can outgrow the project. TurnCrate measures what a backup would take, stores identical blocks once across files and checks every restored byte. One offline CLI. No account, telemetry or runtime dependencies.

[**Download for Windows, macOS or Linux**](https://github.com/libi-dev/turncrate/releases/latest) · [Try the offline demo](https://github.com/libi-dev/turncrate/releases/latest/download/turncrate-demo.html) · [See the benchmark](#when-does-it-help) · [Archive format](docs/format.md)

![Offline TurnCrate report showing an illustrative size estimate, repeated blocks and a searchable list of files](docs/preview.png)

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

Open `usage.html` in a browser. The scan compresses into a byte counter, so it can take time on a large folder. It writes only the requested report. Skip `-report` for terminal output alone. To try the UI without touching your logs, run `./turncrate demo -report sample.html`.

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

A screenshot saved repeatedly with a different timestamp can still have the same encoded bytes. TurnCrate isolates long runs of base64-like characters, splits them into blocks of up to 1 MiB and reuses exact matches across the whole archive. This works on a single huge line, including incomplete JSON. Long strings are a clue, not proof of an image.

Here are three synthetic workloads measured on Windows. Each uses four JSONL files with six messages each. The first two contain 1 MiB of base64 per message. The comparison uses Python ZIP Deflate at level 6. Sizes are bytes.

| Input | Original | Ordinary ZIP | TurnCrate | Restored bytes |
| --- | ---: | ---: | ---: | :---: |
| Same payload 24 times | 25,167,230 | 19,064,749 | **797,906** | Match |
| 24 unique payloads | 25,167,230 | 19,064,341 | **18,944,240** | Match |
| Tiny text messages | 590 | **594** | 1,674 | Match |

The first case deliberately favors deduplication. Real screenshots often differ. For small, text-only backups a plain ZIP may be simpler and smaller. Run `scan` on your own data before deciding. The screenshot above uses illustrative data separate from this benchmark.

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

[Report a bug](https://github.com/libi-dev/turncrate/issues) with your OS, version and a synthetic example. Please leave real session data out of issues. If TurnCrate helps you keep a conversation you care about, a GitHub star helps others find it.

[MIT license](LICENSE) · Built with help from OpenAI Codex.
