# Updates and recovery

Choose one installation method per Windows user. Close active sessions and make a private backup of the data directory before changing versions. Compare the ZIP hash with its entry in a trusted copy of `SHA256SUMS` before extraction.

```powershell
Get-FileHash .\codxs-0.8.0-rc.4-windows-amd64.zip -Algorithm SHA256
```

## Shared Resources

Upgrades keep the current source and explicit switches. An older registry without a source policy keeps its legacy behavior. If your previous version had no instructions setting, the switch may appear enabled. Earlier approvals for MCP servers and skills do not cover global instructions. If you upgrade from RC.2, you may see **Review required** even after MCP servers and skills have synced. Inspect the source and use **Review changes** before the first copy of global instructions.

Before returning to RC.2, pause sharing and back up the registry, catalog, instruction recovery data and workspace files together. RC.2 cannot manage instruction blocks. They remain visible to Codex. Remove them through **Review changes** first if needed. Keep the source unchanged while using RC.2. Changing it resets publication history, including the saved instruction preferences. After upgrading again, verify the source, switches and preview before resuming.

## PowerShell

Run the installer from a verified extracted package. It adds `$HOME\.local\bin` to your PATH. Reopen the terminal if necessary. Data lives in `$HOME\.local\share\codxs`. Use one command at a time.

| Task | Command |
| --- | --- |
| Update from the extracted package | `.\install.ps1 -Update` |
| Inspect installation state | `& "$HOME\.local\bin\codxs-admin.ps1" status` |
| Restore the previous binary and keep settings | `.\install.ps1 -Rollback` |
| Uninstall and keep workspace data | `.\install.ps1 -Uninstall` |

Uninstall keeps the shared bin directory and its PATH entry. Other commands may depend on them.

If status reports `recovery_required`, keep the pending snapshot and retry the interrupted operation from the verified package.

## Codex CLI

Discovery checks the saved path, absolute PATH entries, known npm package layouts and local WinGet package folders. Automatic candidates must have a valid recognized OpenAI Authenticode signature or match the SHA-256 of a previously verified executable. The launcher checks the saved file before reuse. Paths from older releases without a digest may require renewed approval. A compatible CLI can be unsigned.

To approve a file, verify its origin first. Choose **Settings → Advanced → Codex CLI → Select executable** or use one of the following commands from the extracted package. An explicit path takes priority and authorizes a version probe. Invalid explicit paths fail without selecting a different file.

```powershell
.\install.ps1 -Native 'C:\Tools\Codex\codex.exe'
.\install.ps1 -Portable -Native 'C:\Tools\Codex\codex.exe'
```

Use **Detect again** to retry automatic resolution. The portable launcher uses Windows PowerShell for discovery and repair. The local Scoop hook accepts `CODXS_SCOOP_NATIVE` for an explicit path. The WinGet layout uses `.\install.ps1 -WinGet` for repair. These manifests are for local validation only.

## Existing accounts

With an empty registry, CodXS looks for local setup files in `CODEX_HOME` and `%USERPROFILE%\.codex`. Detection does not verify a login. Select a folder and confirm import before CodXS checks the account. File-based ChatGPT credentials support local identification. With keyring or automatic storage, identity and limits may be unavailable even if native login works.

**Skip for now** dismisses automatic account discovery. Use **a → Detect existing setup** to check again or **a → Import existing account** to enter a folder manually. Removing a registration keeps its files. Shared resources require explicit approval for an external destination. Use **Sign in with another account** for a separate home.

## Portable

Keep the extracted files together and run `.\codxs.exe`. To preconfigure discovery, run `.\install.ps1 -Portable`.

Portable copies share `%LOCALAPPDATA%\CodXS\Portable` for the current Windows user. They do not import installed profiles automatically. Keep the previous verified ZIP for rollback. Extract each version into a separate folder. Removing a program folder leaves the data intact.

After each change, run `codxs --json doctor` and compare IDs and homes from `codxs --json list` with the previous results. For portable copies, use `.\codxs.exe` in both commands.

## Integration

Call `codxs.exe` directly. Validate the [JSON v1 envelope](CLI.md), treat registration IDs as opaque and preserve argument boundaries and child exit codes. For `run --unmanaged --no-sharing --project PATH --id ID -- exec --json ...`, consume this exact first line before decoding native JSONL events.

```text
CodXS: unmanaged task (remote mode disabled or unsupported for this subcommand)
```
