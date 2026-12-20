# Changelog

## 0.8.0-rc.3

- Start sharing eligible resources from the first managed workspace on new installations.
- Sync global Codex instructions while preserving personal notes. Review adoption, conflicts and undo per workspace.
- Keep protected resources pending while independent updates proceed. Allow launches when sharing fails.
- Preserve existing preferences and require review before older policies can distribute instructions.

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
