# Find one Codex CLI conversation in a backup

You fixed an HTTP 429 error a few weeks ago. You remember the header `Retry-After`, but neither the session ID nor the date. This walkthrough finds the matching transcript and restores only that JSONL file to a new directory.

[**Try it in your browser**](https://libi-dev.github.io/turncrate/codex/) · [Download TurnCrate](https://github.com/libi-dev/turncrate/releases/latest) · [Skip to your own sessions](#back-up-your-own-codex-cli-sessions)

The example uses three fictional, abbreviated Codex CLI transcripts. You can complete it without a Codex account or your own session files.

## Try the three-session archive

Open the [browser demo](https://libi-dev.github.io/turncrate/codex/) and try these queries.

| Search | Expected result | Why |
| --- | --- | --- |
| `rollout` | All three files | It appears in each filename. |
| `429` | April 9 only | The user mentioned the status code. |
| `Retry-After` | April 9 only | Codex mentioned the header in its answer. |
| `retry-after` | No matches | Search is literal and case-sensitive. |

Select a result and choose **Save JSONL**. The browser uses TurnCrate's Go code compiled to WebAssembly to read the embedded archive, check the blocks and verify the file digest. The preview shows just the messages. The download includes the metadata too.

## Repeat it in a terminal

Extract the [CLI for your platform](https://github.com/libi-dev/turncrate/releases/latest) into an empty folder. Save [codex-demo.zip](https://libi-dev.github.io/turncrate/codex/codex-demo.zip) beside the executable and **leave the demo zipped**. Open a terminal in that folder.

### macOS and Linux

```sh
chmod +x ./turncrate
./turncrate verify codex-demo.zip
./turncrate find -text "Retry-After" codex-demo.zip
```

### Windows PowerShell

```powershell
.\turncrate.exe verify codex-demo.zip
.\turncrate.exe find -text "Retry-After" codex-demo.zip
```

Both examples print the same two lines.

```text
Verified all 3 archived files.
2026/04/09/rollout-2026-04-09T10-00-00-019d60a0-0000-7000-8000-000000000002.jsonl
```

### Restore and inspect the match

Use the full relative path from `find`, with forward slashes even on Windows. Choose a new output directory each time. TurnCrate recreates the date folders inside it.

**macOS and Linux**

```sh
file="2026/04/09/rollout-2026-04-09T10-00-00-019d60a0-0000-7000-8000-000000000002.jsonl"
./turncrate restore -file "$file" -to one-session codex-demo.zip
grep -F 'Retry-After' "one-session/$file"
```

**Windows PowerShell**

```powershell
$file = "2026/04/09/rollout-2026-04-09T10-00-00-019d60a0-0000-7000-8000-000000000002.jsonl"
.\turncrate.exe restore -file "$file" -to one-session codex-demo.zip
Select-String -LiteralPath "one-session/$file" -SimpleMatch "Retry-After"
```

Look for the sentence “Honor Retry-After before sending another request.” The file contains three JSON records. The archive still holds all three sessions. A normal ZIP extractor would give you [blocks and a manifest](format.md) instead of reconstructed transcripts.

## Back up your own Codex CLI sessions

1. Finish your work and close any Codex processes writing to the logs. Run the commands from a separate terminal in a **private folder outside the logs** with room for a second copy.
2. Locate your [Codex home directory](https://developers.openai.com/codex/config-advanced/). It defaults to `~/.codex` and can be set with `CODEX_HOME`. The [Codex rollout layout](https://github.com/openai/codex/blob/main/codex-rs/rollout/src/list.rs) normally places local transcripts under `sessions/YYYY/MM/DD/`. Check the machine or WSL environment where Codex ran.
3. Start with `scan`. If the selected file count and estimated size look right, run `pack` and `verify`. The example selects only JSONL files under `sessions`. If you also have an `archived_sessions` folder, back it up separately under a different name. Avoid packing the whole Codex home directory.

**macOS and Linux**

```sh
logs="${CODEX_HOME:-$HOME/.codex}/sessions"
./turncrate scan -json "$logs"
```

```sh
./turncrate pack -out codex-backup.zip "$logs"
./turncrate verify -against "$logs" codex-backup.zip
./turncrate find -text "Retry-After" codex-backup.zip
```

**Windows PowerShell**

```powershell
$codexDir = if ($env:CODEX_HOME) { $env:CODEX_HOME } else { Join-Path $HOME ".codex" }
$logs = Join-Path $codexDir "sessions"
.\turncrate.exe scan -json "$logs"
```

```powershell
.\turncrate.exe pack -out codex-backup.zip "$logs"
.\turncrate.exe verify -against "$logs" codex-backup.zip
.\turncrate.exe find -text "Retry-After" codex-backup.zip
```

Replace `Retry-After` with a non-sensitive phrase or session ID. A match can be a reference in another conversation. Use the restore command above with the returned path, a fresh folder and `codex-backup.zip`. To check the archive later without the originals, run `verify codex-backup.zip` without `-against`.

### What a successful restore means

- **You get the saved transcript bytes.** TurnCrate does not update Codex's history index, resume a thread, recover missing logs or restore project files. Keep restored files separate from live sessions.
- **Your originals stay in place.** The archive takes additional space. A plain ZIP can be smaller for short text logs.
- **Your backup is unencrypted.** Keep it private. Logs can contain source code, credentials and personal data. Search terms can persist in shell history. Use only synthetic examples in public bug reports.

### Reproduce the demo from source

From the repository root with Go 1.25+ and Python 3.9+, run these commands in a POSIX shell. The [fixture generator](../tools/codex_demo.py) uses a temporary directory, verifies the archive against its inputs, checks search results and compares the restored bytes. Omit `--write web/codex-demo.zip` to run only the test.

```sh
go build -trimpath -o turncrate .
python3 tools/codex_demo.py ./turncrate --write web/codex-demo.zip
GOOS=js GOARCH=wasm go build -trimpath -ldflags="-s -w" -o web/turncrate.wasm .
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" web/
python3 -m http.server 8000 --bind 127.0.0.1 --directory web
```

Open [localhost:8000](http://127.0.0.1:8000). The hosted page also includes the site logo and preview image. When redistributing the Go runtime, include its [license](https://go.dev/LICENSE).
