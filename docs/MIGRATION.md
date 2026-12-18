# Updates and recovery

Choose one installation method per Windows user. Close active sessions and make a private backup of the data directory before changing versions. Compare the ZIP hash with its entry in a trusted copy of `SHA256SUMS` before extraction.

```powershell
Get-FileHash .\codxs-0.8.0-rc.1-windows-amd64.zip -Algorithm SHA256
```

## PowerShell

Run the installer from a verified extracted package. It adds `$HOME\.local\bin` to your PATH. Reopen the terminal if necessary. Data lives in `$HOME\.local\share\codxs`. Use one command at a time.

| Task | Command |
| --- | --- |
| Update from the extracted package | `.\install.ps1 -Update` |
| Inspect installation state | `& "$HOME\.local\bin\codxs-admin.ps1" status` |
| Restore the previous binary and keep settings | `.\install.ps1 -Rollback` |
| Uninstall and keep workspace data | `.\install.ps1 -Uninstall` |

Uninstall keeps the shared bin directory and its PATH entry. Other commands may depend on them.

If status reports `recovery_required`, keep the pending snapshot and retry the interrupted operation from the verified package. If Codex moved, run `.\install.ps1 -Native 'C:\Tools\Codex\codex.exe'` with the actual trusted path. The installer runs `--version` to check compatibility. Verify the publisher separately.

## Portable

Keep the extracted files together. Replace the example path with the absolute path to your trusted native Codex executable.

```powershell
.\install.ps1 -Portable -Native 'C:\Tools\Codex\codex.exe'
.\codxs.exe
```

Portable copies share `%LOCALAPPDATA%\CodXS\Portable` for the current Windows user. They do not import installed profiles automatically. Keep the previous verified ZIP for rollback. Extract each version into a separate folder. Removing a program folder leaves the data intact.

After each change, run `codxs --json doctor` and compare IDs and homes from `codxs --json list` with the previous results. For portable copies, use `.\codxs.exe` in both commands.

## Integration

Call `codxs.exe` directly. Validate the [JSON v1 envelope](CLI.md), treat registration IDs as opaque and preserve argument boundaries and child exit codes. For `run --unmanaged --no-sharing --project PATH --id ID -- exec --json ...`, consume this exact first line before decoding native JSONL events.

```text
CodXS: unmanaged task (remote mode disabled or unsupported for this subcommand)
```
