# Shared catalog v1

Use this reference if you’re writing a tool that reads or updates the local CodXS catalog.

## Integration boundaries

The catalog is a local file contract. Each client reads, writes, locks and translates definitions and applies them to its own profiles. Clients need no shared service, RPC endpoint or profile registry. Each client owns its identities, project bindings, histories, credentials, trust decisions, model choices and permissions.

Run `codxs mcp path` to locate the catalog. The Windows launcher sets `CODXS_CATALOG_HOME` to the `catalog` directory under its data root. Without this variable the library falls back to `CODXS_HOME/shared`. Point other clients on the same OS at the same private native directory, outside all profile and authentication directories. Keep separate catalogs for Windows and WSL. Import reviewed definitions separately. There is no cross-system replication.

| File | Purpose |
| --- | --- |
| `catalog.json` | Active UTF-8 document, replaced atomically |
| `catalog.lock` | Exclusive file lock for updates and reconciliation |
| `revisions/<sha256>.json` | Private prior document indexed by the SHA-256 of its exact bytes |
| `config.toml` | Read-only seed for legacy MCP definitions until the first active document exists |

## Document

This example includes two transports and one skill.

```json
{
  "version": 1,
  "mcpServers": {
    "docs": {"url":"https://example.org/mcp","bearer_token_env_var":"DOCS_MCP_TOKEN"},
    "local": {"command":"example-mcp","args":["--stdio"],"env_vars":["DOCS_REGION"]}
  },
  "skills": {
    "demo": {
      "SKILL.md": {"text":"---\nname: demo\ndescription: Example\n---\nInstructions\n"},
      "scripts/run.sh": {"text":"#!/bin/sh\necho example\n","executable":true}
    }
  }
}
```

- Set `version` to integer 1. Both maps are mandatory. If present, `previous` is a 64-character lowercase hexadecimal SHA-256 digest. Reject other top-level keys and documents larger than 32 MiB.
- Use 1–96 ASCII characters for names. Start with a letter, digit, underscore or hyphen. Periods are also allowed inside the name. Avoid reserved names, sensitive information and case-insensitive collisions.
- Each MCP server has one transport. STDIO uses `command` with optional string arrays `args` and `env_vars`. HTTP uses `url` without a username, password, query or fragment. Optional fields include `bearer_token_env_var` and `env_http_headers`, which maps headers to variable names. Both transports accept booleans `enabled` and `required` and positive timeouts `startup_timeout_sec` and `tool_timeout_sec` in seconds. Import must never infer versions, resolve executables, download packages or start servers.
- Environment references match `[A-Z_][A-Z0-9_]{0,127}`. The adapter rejects `OPENAI_`, `CODEX_`, `CODXS_`, `ANTIGRAVITY_` and `CHATGPT_` prefixes. Keep account authentication variables private. Resolve MCP credentials at runtime. Store references without interpolation. Keep secrets out of names, URLs, arguments, files and logs. Pattern checks can miss secrets. Inspect sources before import.
- Skills map relative paths with `/` separators to objects with UTF-8 `text` and an optional `executable` boolean that defaults to false. Start `SKILL.md` with front matter between `---` lines. Match `name` to the identifier and supply a nonempty `description`. Each package supports up to 512 files and 4 MiB. CodXS rejects links, binary files, hidden or unsafe paths, recognized credential files and incompatible formats. Exclude built-in and control skills from automatic imports. Sync never runs skill scripts.

## Adapters

| Input | Conversion |
| --- | --- |
| Codex TOML | Import the selected `mcp_servers.NAME` table. Preserve argument order, options and references. Reject literal `env` and `http_headers` values. |
| MCP JSON | Extract `mcpServers.NAME`. Accept a compatible `type` of `stdio`, `http` or `streamable-http`. Map `env` values of the form `${NAME}` with matching names to `env_vars` and header references to `env_http_headers`. |
| Skill directory or its `SKILL.md` | Read package text without following links or executing content. |

CodXS writes a delimited block in `config.toml` and skill packages in `skills/NAME`. The `.hub-skill-v1` marker verifies name and content before replacement. Other clients need their own adapters, markers, destinations and trust policies. If a field cannot be represented, report the difference and leave the local copy intact. Preserve the full shared definition.

Absolute Unix commands on Windows, and Windows paths or `.exe`, `.cmd` and `.bat` commands on Linux, produce `unsupported_platform`. Check argument paths, installed dependencies and credentials on each system.

## Publishing and recovery

1. When both locks are required, acquire the local registry lock before `catalog.lock`. Use the same exclusive OS file lock as `gofrs/flock` with a bounded wait. Keep the lock file in place. Reread the source under the lock.
2. Validate the version, schema and limits before applying definitions. On first publication migrate compatible seed entries only. Stop on errors without discarding entries. Preview may create a directory and lock without publishing or installing resources.
3. Serialize the previous state deterministically into `revisions`. Set `previous` to the SHA-256 of those bytes. CodXS uses Go's `encoding/json.Marshal` with no indentation or final newline. Field order is `version`, `previous`, `mcpServers`, `skills`. Map keys are sorted. Verify historical files without reformatting them. The displayed ID hashes the local serialization.
4. Write a temporary file on the same filesystem, flush it, close it and rename it to `catalog.json`. This commits the revision. Apply it to the writer's managed profiles and release the lock. Other clients reconcile their own profiles on the next sync, creation or launch. Leave other registries untouched.
5. Each file is published atomically. The operation spans multiple files without a distributed transaction. CodXS prepares and verifies skills in a temporary directory, swaps them by renaming and restores them on error. Interruption between renames can leave a temporary gap and staging files outside `skills`. After filesystem recovery, rerun `catalog sync`. Preserve local differences and unrecognized directories.
6. Inspect `pending` and `profiles` even on success. Resolve conflicts and sync pending copies after a committed publication. Check the current state before repeating a registration. `catalog rollback [REV]` republishes an earlier state as a new revision. `mcp rollback` and `skills rollback` find the last change to the selected resource type and preserve the other map. Rollback retains history, sessions and sign-ins.

Keep authentication files out of the catalog and its history. Access depends on user permissions and inherited ACLs. Keep backups private and restrict the catalog to trusted users.
