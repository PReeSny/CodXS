
# CodXS

**Codex eXtended Sessions** is a terminal workspace manager for Codex on Windows. Switch accounts, check usage limits and open a project with the right workspace.

![CodXS starts in a terminal, selects Platform in Studio, sets it as the default and opens a new window from Commands.](docs/media/codxs.gif)

[Static screenshot](docs/media/accounts.png) · Recorded with fictional accounts and simulated limits.

## Features

- Switch workspaces by account and compare usage limits and reset times.
- Set a default workspace or bind a project to one.
- Review MCP servers, skills and [global Codex instructions](docs/CLI.md#global-instructions) before sharing them.

## Installation

CodXS 0.8.0-rc.2 requires Windows x64 and a separate installation of Codex CLI.

**Quick install** · Run in Windows PowerShell 5.1 or PowerShell 7.

```powershell
irm https://preesny.github.io/CodXS/install.ps1 -UseBasicParsing | iex
```

This command downloads and executes the [public installer](https://preesny.github.io/CodXS/install.ps1). Review the script before running it.

```powershell
codxs
```

**Manual installation** · Download the ZIP from the [release page](https://github.com/PReeSny/CodXS/releases/tag/v0.8.0-rc.2), verify it against a trusted copy of `SHA256SUMS` and extract the entire archive.

```powershell
.\install.ps1
codxs
```

**Portable ZIP** · Run `.\codxs.exe` in the extracted folder. Portable copies share data for the current Windows user.

CodXS automatically looks for a trusted `codex.exe`. If it cannot verify your installation, [select the executable manually](docs/MIGRATION.md#codex-cli). See [updates, recovery and removal](docs/MIGRATION.md) for maintenance.

**Scoop and WinGet** · Local manifests are included for validation. Neither catalog is a published installation channel for this candidate.

## Quick start

Choose **Import existing account** to review the detected Codex home. Confirm the folder and choose whether to make it your default workspace. You can also sign in separately or skip setup and return with **a**.

Import references the original folder. Conversations, sessions, settings, MCPs and skills stay in place. An existing login can be reused while valid. The original `codex` command runs independently, but both tools use the same account state in an imported folder. Signing out affects both.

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
