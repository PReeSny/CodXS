# CodXS

CodXS (Codex eXtended Sessions) is a terminal workspace manager for **Codex CLI on Windows**.

Switch between accounts, compare usage limits and open a project in the right workspace. If you use the same tools across accounts, you can share MCP servers, skills and global instructions while keeping separate notes for each workspace.

![CodXS starts in a terminal, selects Platform in Studio, sets it as the default and opens a new window from Commands.](docs/media/codxs.gif)

[Static screenshot](docs/media/accounts.png) · Recorded with fictional accounts and simulated limits.

## Features

- Group workspaces by account and compare usage limits and reset times.
- Set a default workspace or assign a different one to a project folder.
- Import an existing Codex setup without moving its files.
- Sync MCP server configurations, skills and [global instructions](docs/CLI.md#global-instructions).
- Inspect pending changes and resolve conflicts before approving them.

## Installation

**Requirements** · Windows x64 and a separate installation of Codex CLI.

[0.8.0-rc.3](https://github.com/PReeSny/CodXS/releases/tag/v0.8.0-rc.3) is a pre-release. The executable is unsigned.

**Quick install** · This installs the version currently published on GitHub Pages. Review the [public installer](https://preesny.github.io/CodXS/install.ps1) first. The following command downloads and runs it in Windows PowerShell 5.1 or PowerShell 7.

```powershell
irm https://preesny.github.io/CodXS/install.ps1 -UseBasicParsing | iex
```

Open a new terminal and start CodXS.

```powershell
codxs
```

**Manual installation** · Download the ZIP from the [release page](https://github.com/PReeSny/CodXS/releases/tag/v0.8.0-rc.3), verify it against a trusted copy of `SHA256SUMS` and extract the entire archive.

```powershell
.\install.ps1
codxs
```

**Portable ZIP** · Run `.\codxs.exe` in the extracted folder. Portable copies share data for the current Windows user.

CodXS automatically looks for a trusted `codex.exe`. If it cannot verify your installation, [select the executable manually](docs/MIGRATION.md#codex-cli). See [updates, recovery and removal](docs/MIGRATION.md) for maintenance.

**Scoop and WinGet** · The manifests are for local testing. This release candidate is unavailable through either catalog.

## Quick start

Run `codxs` and choose how to start.

- **Import existing account** to use your current Codex setup. Confirm the folder and choose whether to make it your default workspace.
- **Sign in with another account** to use a separate Codex home.
- **Skip for now** to explore first. Press **a** to add an account later.

## Accounts and privacy

Importing keeps your conversations, settings, MCP configurations and skills in their original folder. CodXS and Codex CLI use the same login for that folder. **Signing out in either tool signs you out of both.**

Separate workspaces run under the same Windows user and may share the operating system’s credential store. Review [Security](SECURITY.md) before sharing tools or instructions.

## Shared Resources

Suppose you want every workspace to follow the same coding conventions. Put them in the global `AGENTS.md` of one workspace, called the **source**. CodXS copies the file’s contents into a managed block above each receiving workspace’s personal notes. Keep private notes out of the source file. Start a new Codex session to pick up changes.

On a fresh installation, the first workspace that CodXS manages becomes the source. CodXS syncs eligible changes when you add a managed workspace and checks again before launch. Changing the default workspace with **f** leaves the source unchanged.

In **Settings → Shared Resources**, change the source, exclude a workspace or pause synchronization. Pausing keeps existing copies. Open **Review changes** to inspect differences, resolve conflicts or undo instruction changes. Imported workspaces require your approval and a fresh review for instruction updates.

Upgrading from RC.2? Previous approvals for MCP servers and skills do not cover global instructions. See [updates and recovery](docs/MIGRATION.md#shared-resources).

## Keybindings

| Key | Action |
| --- | --- |
| ↑ / ↓ | Move |
| Enter / Space | Select, launch or confirm |
| Esc / Tab | Go back or switch sections |
| a / e / x | Add, edit or remove a registration |
| f / w | Set the default or open a new window |
| ? / r / q | Commands, refresh or quit |

New windows can use the Windows console host. Experimental tabs require Windows Terminal or WezTerm.

## CLI

```powershell
codxs workspace list
codxs open
codxs doctor
```

`codxs open` uses the default workspace. `codxs run` prefers an explicit selection, then the closest project binding, then the default. See the [CLI and JSON reference](docs/CLI.md).

## License and credits

Derived from [CodexM](https://github.com/iamcc30/codexm) under the [MIT license](LICENSE). See [third-party notices](THIRD-PARTY-NOTICES).

CodXS is an independent project with no official affiliation with OpenAI.
