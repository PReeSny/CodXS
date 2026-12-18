# CodXS

**Codex eXtended Sessions** is a terminal workspace manager for Codex on Windows. Switch accounts, check usage limits and open a project with the right workspace.

![CodXS starts in a terminal, selects Platform in Studio, sets it as the default and opens a new window from Commands.](docs/media/codxs.gif)

[Static screenshot](docs/media/accounts.png) · Recorded with fictional accounts and simulated limits.

## Installation

**PowerShell** · Install Codex CLI first. Verify `codxs-0.8.0-rc.1-windows-amd64.zip` against a trusted `SHA256SUMS` file, extract it and run this command from the extracted folder.

```powershell
.\install.ps1
```

The installer adds `codxs` to your user PATH. If it cannot find Codex, pass `-Native` with the full path to `codex.exe`.

| Method | Availability for 0.8.0-rc.1 |
| --- | --- |
| Portable ZIP | Run `.\codxs.exe` from the extracted folder. [Connect Codex CLI](docs/MIGRATION.md#portable) before launching a workspace. |
| Scoop | No published manifest for this candidate. |
| WinGet | No published catalog entry for this candidate. |

Use a local package for this candidate. See the [release notes](CHANGELOG.md) and [update, rollback and uninstall instructions](docs/MIGRATION.md).

## Features

- Group workspaces by account and compare remaining limits and reset times.
- Save a default workspace or bind a project directory to a specific one.
- Review changes before sharing MCP server settings and skills across workspaces.

## Usage

Run `codxs` and choose **Sign in to Codex** or **Import existing account**. Import keeps the original directory in use.

In **Accounts**, select a group and press **Enter** to move into it. Choose a workspace and press **f** to make it the default (★). Press **Enter** to launch it. **Last used** marks the most recent successful launch.

## Keybindings

| Key | Action |
| --- | --- |
| ↑ / ↓ | Move the selection |
| Enter / Space | Enter a group, open a workspace or confirm |
| Esc | Go back or cancel |
| Tab / Shift+Tab | Switch between Accounts and Settings |
| `a` / `e` / `x` | Add, edit or remove a registration |
| `f` / `w` | Set the default or open a new window |
| `?` | Search Commands |
| `r` / `q` | Refresh or quit |

## CLI

```powershell
codxs workspace list
codxs open
codxs doctor
codxs --json capabilities
```

`codxs open` uses the default workspace. `codxs run` prefers an explicit selection, then the closest project binding, then the default. The native `codex` command stays independent. See the [CLI and JSON v1 reference](docs/CLI.md).

## Requirements

- Windows amd64 and the native Codex CLI.
- Windows PowerShell 5.1 or PowerShell 7 for setup.
- Windows Terminal or WezTerm for experimental tab and window support.

## License and credits

Derived from [CodexM](https://github.com/iamcc30/codexm) under the [MIT license](LICENSE). See [third-party notices](THIRD-PARTY-NOTICES).

CodXS is an independent project with no official affiliation with OpenAI.
