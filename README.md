# CodXS

A workspace manager for Codex CLI on Windows.

Check your usage limits, switch accounts and open projects
with the right workspace from a single terminal.

![CodXS compares usage limits, selects Platform under Studio and sets it as the default workspace.](docs/media/codxs.gif)

[Static screenshot](docs/media/accounts.png) · Fictional accounts and simulated limits. Blue highlights were added to the recording.

## Features

- Assign a workspace to a project folder so `codxs run` can pick it up automatically.
- Import an existing Codex setup without moving its files.
- Share MCP server configurations, skills and [global instructions](docs/CLI.md#global-instructions). Review conflicts before applying changes.

## Installation

**Requirements** · Windows x64 and a separate installation of Codex CLI.

[0.8.0-rc.4](https://github.com/PReeSny/CodXS/releases/tag/v0.8.0-rc.4) is a pre-release. The executable is unsigned.

**Quick install** · This installs the version currently published on GitHub Pages. Review the [public installer](https://preesny.github.io/CodXS/install.ps1) first. The following command downloads and runs it in Windows PowerShell 5.1 or PowerShell 7.

```powershell
irm https://preesny.github.io/CodXS/install.ps1 -UseBasicParsing | iex
```

Open a new terminal and start CodXS.

```powershell
codxs
```

**Install RC.4 manually** · Download the Windows x64 ZIP from the [release page](https://github.com/PReeSny/CodXS/releases/tag/v0.8.0-rc.4). In the download folder, run:

```powershell
Get-FileHash .\codxs-0.8.0-rc.4-windows-amd64.zip -Algorithm SHA256
```

Compare the result with the ZIP entry in a trusted copy of `SHA256SUMS`. If they match, extract the entire archive and run these commands from the extracted folder.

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

Your default workspace is the one `codxs open` uses. Your sharing source is the one you copy settings from. Changing the default with **f** leaves the source unchanged.

For example, put shared coding conventions in the source workspace’s global `AGENTS.md`. CodXS copies its contents into a managed block above each receiving workspace’s personal notes. Keep private information out of the source file. Start a new Codex session to pick up changes.

![CodXS enables Global Instructions, reviews the shared block and previews it above a workspace’s personal notes.](docs/media/global-instructions.gif)

On fresh installations, the first managed workspace becomes the source. CodXS checks for updates when you add a managed workspace and before launch. Imported sources require manual sync. To receive changes in an imported workspace, give consent and review the proposed updates.

In **Settings → Shared Resources**, you can change the source, exclude a workspace or pause synchronization. Pausing keeps existing copies. Open **Review changes** to inspect differences, resolve conflicts or undo instruction changes.

Upgrading from RC.2? Previous approvals for MCP servers and skills do not cover global instructions. See [updates and recovery](docs/MIGRATION.md#shared-resources).

## Keybindings

| Key | Action |
| --- | --- |
| ↑ / ↓ | Move |
| Enter / Space | Select, launch or confirm |
| Esc / Tab | Go back or switch sections |
| a / e | Add or edit a workspace |
| x | Remove a workspace from the list and keep its files |
| f / w | Set the default or open a new window |
| ? / r / q | Commands, refresh or quit |

New windows can use the Windows console host. Experimental tabs require Windows Terminal or WezTerm.

## CLI

```powershell
codxs workspace list
codxs open
codxs doctor
```

- `codxs open` opens the default workspace and ignores project bindings.
- `codxs run` uses an explicit selection first, then the closest project binding, then the default.

See the [CLI and JSON reference](docs/CLI.md).

## License and credits

CodXS stands for Codex eXtended Sessions. The project is derived from [CodexM](https://github.com/iamcc30/codexm) under the [MIT license](LICENSE). See [third-party notices](THIRD-PARTY-NOTICES).

CodXS is an independent project with no official affiliation with OpenAI.
