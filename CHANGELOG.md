# Changelog

## 0.8.0-rc.4

- You can open CodXS and use available workspaces even when another workspace is offline.
- Profile and workspace lists flag incomplete results and return an error when every registered workspace is offline. Status checks report unavailable workspaces.
- Resolving a conflict in global instructions keeps unrelated MCP server and skill conflicts visible. The result reflects the remaining choices.
- Resizing the terminal during review keeps the selected action and destination in focus.
- Shared Resources now shows when a sharing policy still needs review.
- After an upgrade from RC.2, syncing MCP servers and skills no longer hides a pending review of global instructions.
- A partial sync counts each failed workspace once.

## 0.8.0-rc.3

- On fresh installations, CodXS uses the first managed workspace as the source for shared MCP server configurations, skills and global instructions.
- CodXS syncs eligible changes when you add a managed workspace and checks again before launch. You can still launch a session if synchronization fails.
- Shared instructions appear above personal notes in each workspace’s global `AGENTS.md`. You can review differences and undo changes per workspace.
- Changes that need approval stay pending while other updates proceed.
- Upgrades preserve your sharing preferences. Previous approvals for MCP servers and skills do not authorize sharing global instructions.

## 0.8.0-rc.2

- Discover trusted Codex executables across installation methods and repair moved paths from Settings.
- Review existing Codex homes before importing. Optionally set a default workspace or skip setup.
- Keep imported data in place and confirm logout from a shared account.
- Clarify Windows console fallback, experimental tabs and local package validation.

## 0.8.0-rc.1

CodXS is a Windows amd64 release candidate derived from [CodexM](https://github.com/iamcc30/codexm) under the [MIT license](LICENSE).

- Run `codxs` to manage workspaces grouped by account. A star marks the default workspace. **Last used** marks the most recent successful launch.
- New installations open in Accounts with block usage bars. Existing installations retain their preferences.
- Launch locally while changes to shared MCP servers and skills await review.
- Use the [CLI and JSON v1 reference](docs/CLI.md) for integrations. When reading native JSONL, handle the [CodXS preamble](docs/MIGRATION.md#integration) first.

### Installation and updates

Install the native Codex CLI first. Verify the Windows ZIP against a trusted copy of `SHA256SUMS`, extract it and run `.\install.ps1` in PowerShell, or use the portable copy. See [updates, rollback and removal](docs/MIGRATION.md). Back up workspace data before updating. Rollback restores the previous binary and keeps current data.

Scoop and WinGet manifests are for review pending publication and catalog acceptance. Opening tabs and windows is experimental.
