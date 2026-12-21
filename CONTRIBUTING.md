# Contributing to CodXS

Use Windows amd64, Go 1.27.5, PowerShell 7.2 or later and Python 3.9 or later. Use fictional accounts, synthetic limits and temporary directories for tests. Keep credentials and session data out of issues and pull requests.

## Reporting a bug

You can report a bug without building CodXS. Include your CodXS version, Windows build, installation method and the shortest steps that reproduce the problem. Tell us what you expected and what happened instead. Use fictional accounts and leave out raw logs, credentials and personal paths.

For security issues, follow the [private reporting guidance](SECURITY.md).

## Local checks

From the repository root, run each check in a fresh PowerShell process. The test harness creates temporary homes and restricts PATH. It shares the host operating system. Keep external terminals and installed accounts out of these tests.

```powershell
$lab = New-Item -ItemType Directory -Path (Join-Path $env:TEMP ([guid]::NewGuid()))
foreach ($job in 'preflight', 'suite', 'vet', 'terminal', 'recovery') {
    & "$PSHOME\pwsh.exe" -NoProfile -File .\scripts\test-isolated.ps1 $job $lab.FullName
    if ($LASTEXITCODE) { throw "Failed $job" }
}
```

## Code map

- `cmd/codxs` resolves installation paths. `internal/cli` handles commands and the [JSON v1 contract](docs/CLI.md). `internal/config` locks the registry during updates.
- `internal/tui` renders the terminal interface. `internal/codex` starts Codex CLI. Session markers pair a process identity with a hashed workspace reference.
- `internal/appserver`, `internal/monitor` and `internal/dashboard` handle queries and monitoring. `internal/session` manages optional project mirroring. `internal/sharedmcp` validates, publishes and recovers [catalog revisions](docs/CATALOG-V1.md).

Include the steps to reproduce the issue and the checks you ran. Preserve the [MIT license](LICENSE), CodexM attribution and [third-party notices](THIRD-PARTY-NOTICES).
