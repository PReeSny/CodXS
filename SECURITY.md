# Security

Please do not post vulnerability details in a public issue. On the repository’s **Security** tab, use **Report a vulnerability** if available. If you cannot find that option, ask the maintainer for a private reporting channel without disclosing the issue. Include the version, Windows build and steps to reproduce with fictional accounts. Omit credentials, email addresses, registry files, terminal logs and screenshots from public reports.

## Workspace data

Each workspace uses a separate Codex home under the same Windows user. The operating system may share credential stores. Imported directories remain in use. Protect launch arguments, JSON paths, project session mirrors and dashboard access tokens. Keep `.codxs` transcripts out of version control.

Review MCP executable paths and skill contents before sharing. A successful sync confirms that configuration was copied. Verify the software and its permissions separately.

Compare package hashes with a trusted manifest. If a secret is exposed, revoke it before coordinating history cleanup. A new commit leaves earlier copies in the history.
