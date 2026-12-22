# CodXS CLI and JSON v1

Use `codxs`. The native `codex` command is independent of the CodXS registry. In Accounts, **f** saves the focused workspace as the default (★). For `codxs run`, an explicit name or ID takes priority over the closest project binding, which takes priority over the saved default. See [integration and rollback](MIGRATION.md) for the exact preamble of ID-based runs.

The Accounts launcher uses the current working directory for both Enter and **w**. Windows can open a new console when a terminal client is unavailable. Tabs require Windows Terminal or WezTerm. A named CLI launch can honor a configured start directory. External `logout NAME` asks for confirmation because the original Codex login is shared.

Run `codxs help` for interactive commands. Text commands include `ui`, `ui --monitor`, `dashboard`, `run [--project PATH] [--unmanaged] [--no-sharing] [NAME] -- [ARGS]`, `open [NAME] -- [ARGS]`, `login NAME`, `logout NAME`, `shell NAME` and project `session` operations. Run `codxs session` for syntax. `codxs open --id ID` pins a registration. Dashboard access and project session mirroring are opt-in. The monitor uses left/right or 1–6 for views and up/down for rows.

## Selection by registration ID

Use the installed executable from PATH. Show the caller the discovered registrations, then take an explicit ID from that result. Keep the ID opaque. Renaming, grouping and duplicate display labels do not change it. Removal and re-registration issue a new ID.

```powershell
$exe = (Get-Command codxs -CommandType Application -ErrorAction Stop | Select-Object -First 1).Source
$result = & $exe --json list | ConvertFrom-Json
if ($LASTEXITCODE -or !$result.ok -or $result.version -ne 1) { throw 'Discovery failed' }
$result.data.profiles | Select-Object id,name
$id = Read-Host 'Registration ID'
if (@($result.data.profiles | Where-Object id -CEQ $id).Count -ne 1) { throw 'Invalid selection' }
& $exe --json effective --id $id
& $exe --json limits --id $id
& $exe run --unmanaged --id $id -- --version
```

Check exit status and `ok` on every query. Inspect `partial` and per-workspace failures in `codxs --json limits --all`. Unknown availability must not trigger a fallback. Queries accepting `--id ID` immediately after the operation are listed under `capabilities` in `query_by_id`. Use `--json show --id ID` for registration, `--json account --id ID` for authentication, `--json identity --id ID` for grouping and `--json instances --id ID` for process information. Treat output as private.

`codxs open --id ID [ARGS...]` starts in the current directory. `codxs run [--unmanaged] [--no-sharing] [--project PATH] --id ID -- [ARGS...]` passes arguments after the separator to Codex. It honors an explicit project or the workspace start directory. Pinning an ID bypasses binding selection and project session mirroring. A missing, unknown or ambiguous ID fails. Never retry with a different registration.

Use `codxs run --unmanaged --no-sharing --id ID -- ARGS` to skip both automatic distribution and legacy MCP and skill inheritance before launch. This flag applies to one run, leaves installed resources available and preserves global policy. Other runs still follow that policy and may update shared destinations. Place the flag before the selector and separator. Arguments after `--` go to Codex.

For individual queries, distinguish a missing CLI (codex_missing), an invalid path (codex_path_invalid), an incompatible executable (codex_incompatible) and an unconfigured portable copy (portable_unconfigured). Only authentication_failed and session_expired indicate an authentication problem. Retry communication_failed after checking connectivity. Missing quota data alone does not establish that a session expired.

## Listing registrations

`codxs list` prints a table. `codxs --json list` returns `data.profiles` and the saved `data.default`. Both `codxs workspace list` and `codxs --json workspace list` return JSON with `data.workspaces`.

| Registry state | Exit | JSON v1 |
| --- | --- | --- |
| Empty or fully available | 0 | `ok=true`, `partial=false`. An empty registry returns an empty array. |
| Some directories unavailable | 0 | `ok=true`, `partial=true`. The array contains available registrations. `data.failed` lists the omitted names. |
| All registered directories unavailable | 1 | `ok=false`, `error=query_unavailable` |
| Registry unreadable or invalid | 1 | `ok=false`, `error=conflict_or_unavailable` |

Check `partial` before treating a successful inventory as complete. The JSON `code` matches the exit status. Failures omit `data` and `partial` and write the error code to stderr. Successful JSON queries leave stderr empty. Text listings report unavailable names on stderr. The saved default can be unavailable. Reconnect the original directories and list again to recover the same IDs.

The text commands `status --all` and `daemon status` (with no profile or with `--all`) report unavailable names on stderr and return 1 if any directory could not be checked. The collective JSON queries `limits --all` and `identity --all` report individual lookup failures in `data.failed` even if every lookup fails.

## Limits and billing (v1)

For `codxs --json limits --id ID` read `data`. For `--all` read each successful `data.profiles[NAME]`. Both transports project the same fields from `account/rateLimits/read` (Codex CLI 0.178.0, v2 GetAccountRateLimitsResponse).

* `ordinary_usage_allowed` is the server's nullable permission for included usage. `additional_billing` is always `"unknown"` because this RPC supplies no explicit authorization for additional charges.
* `limits` and each `by_id[limit_id]` retain `id`, `name`, `primary` and `secondary`. Each adds nullable `plan_type`, `credits`, `spend_control_reached`, `rate_limit_reached_type` and `individual_limit`.
* `credits` contains nullable `has_credits`, `unlimited` and `balance` (decimal string). These describe the credit pool. Windows describe quota usage. Reset credits are separate.
* `individual_limit` contains `unit`, `limit`, `used`, `remaining_percent` and `resets_at` (Unix seconds). Amounts are decimal strings. For an `"unlimited"` cap ignore the compatibility percentage. `spend_control_reached` reports whether the cap was reached.
* Missing or null observations and unrecognized amount formats yield null. Preserve explicit false and zero. Neither these values, available quota, plan, credits nor spending controls establish whether additional billing is enabled or disabled.

## Automation

Invoke the binary directly, one command per process, with closed stdin. Use `codxs --json [--dry-run] COMMAND [OPTIONS] [ARGS]`. Global flags precede the command. Help and downstream Codex passthrough are outside v1. Use `codxs --json capabilities` for discovery. Never parse TUI or tabular text.

Use `workspace list` and `workspace select NAME ID` to resolve the CLI name and persistent Registration ID. A display name is presentation only. Prefer `default NAME` for the global workspace and `sharing source NAME` for distribution. Legacy account opening preferences remain stored. The launcher waits for explicit workspace selection in a group. The launcher and `open --id` use the current directory. `open` ignores project bindings. `run` resolves explicit selection, then a binding, then the default. Both are outside v1.

Use `permissions NAME yolo --confirm` only with explicit authorization. Legacy `yolo NAME on` without confirmation now returns code 1 and `confirmation_required`. Never retry it automatically with the flag. Read `capabilities.authorization`, `aliases`, `text_aliases` and `settings_keys`. The legacy response still contains a boolean preference. Use `effective` for inherited permissions. For shortcut changes save all seven values together via `settings keys "j k h l / r q"`. Preserve the other keys and their order.

`account` reads authentication and plan. `identity` checks grouping. Native `status` is text only. `limits` reports remaining windows through used percentages and reset timestamps. `usage` reads token history. `mcp` manages catalog definitions and `mcps` queries live servers. `rollback NAME ID` removes an eligible registration, `catalog rollback [REV]` republishes resources and `codxs-admin.ps1 rollback` swaps the installed binary separately.

| Command | Meaning |
|---|---|
| effective [NAME] [-- ARGS] | Preview effective launch defaults and recognized explicit arguments without launching. Unknown policy is not Off |
| permissions [NAME] | Read the effective policy |
| permissions NAME inherited or standard | Inherit native settings or enforce workspace-write with on-request approval |
| permissions NAME custom SANDBOX APPROVAL | Use read-only or workspace-write with on-request or never |
| permissions NAME yolo --confirm | Explicitly authorize unrestricted execution |
| identity NAME or --all | Check authenticated identity and matching workspaces without exposing email. Never merge ambiguous registrations |
| sharing recipient NAME on or off | Include or exclude a managed recipient, or explicitly grant or withdraw external consent. Review external changes |
| capabilities | List supported operations, flags and build version |
| list | Sorted profiles, stable IDs, local paths, ownership and default |
| show NAME | Exact profile, no fallback |
| doctor | Registry and directory validation, codex_found indicates executable discovery only |
| current [PATH] | Deepest binding or default, includes source |
| add [--home NEW_PATH] [--bind PATH] NAME | Create a new file-backed profile, first creation can set default |
| import --home EXISTING_PATH NAME | Reference only, explicit mapping, no default selection |
| workspace list / select NAME [ID] | Resolve exact registrations, optionally guard against name reuse. Selection is read-only |
| workspace label NAME LABEL / --clear | Optional display name, independent of registration |
| workspace group NAME LABEL / --clear | Explicit display group only. Never infer common ownership from email |
| workspace start-dir NAME PATH / --clear | Set the directory for `open NAME` and explicit `run NAME` without --project |
| workspace default NAME | Select the default registration independently of sharing |
| settings spacing compact / comfortable / spacious | Launcher and menu spacing. Default compact |
| settings selection classic / arrow / highlight / underline | Selection cue. Default arrow |
| settings alignment centered / left | Horizontal placement. Default centered |
| settings bars classic / smooth / blocks / text | Limit display. New installations default to blocks |
| settings expand never / last / remember / always | Legacy setting retained for compatibility. The launcher always shows workspace rows |
| settings session MODE | Launcher only. Use replace (default), tab or window. Legacy right and down values in settings and ui.json map to window. Explicit CLI launches stay in the current terminal |
| settings email full / masked / hidden | Email display only. Default masked. Keep account JSON free of addresses |
| sharing status / source NAME or --clear | Change or clear the source. Its registration ID survives renames |
| sharing enabled on or off | Pause sharing without losing scope. Check automatic sync after resuming an older policy. Without a source, opening skips distribution. |
| sharing mcp / skills / instructions / auto on or off | Configure each resource and automatic sync independently |
| sharing preview | Review added, updated, retained, incompatible, conflicts, targets, pending, failed and external |
| sharing sync REVIEW [--prefer-source] | Recompute the plan. Require the preview digest. Replacing catalog conflicts needs explicit approval |
| sharing sync auto | Apply eligible changes under the current policy. Inspect status and pending |
| settings [KEY VALUE or themes or reset] | Read or change CodXS UI preferences or list installed themes |
| skills list / inspect NAME | Package names and metadata only |
| skills create/edit/import NAME PATH | Trusted directory with SKILL.md, distributed to managed profiles |
| skills drop NAME | Remove the catalog entry and verified managed copies |
| mcp create/edit NAME SPEC | Shared URL, argument array or validated MCP object |
| mcp import NAME PATH | Import a single Codex TOML or JSON mcpServers entry |
| mcp inspect/drop NAME | Inspect sanitized metadata or remove an entry |
| mcp/skills/catalog diagnose, preview or sync [NAME] | Detect drift, simulate or reconcile. Check pending, external and per-profile conflicts |
| mcp/skills/catalog rollback [REV] | Republish a prior revision for the selected scope. Preview first |
| catalog create/edit NAME SPEC | Shared HTTP URL or JSON string array with executable and arguments. Never pass secrets |
| catalog drop NAME | Remove the shared definition and synchronize managed profiles |
| catalog sync | Reconcile all managed profiles. Inspect pending names even after success |
| bindings | List project paths and their registered names |
| daemon start/status/stop NAME | Exact managed daemon, no forced stop. Preview returns the current state |
| instances NAME | Managed state and detectable external PIDs with matching home |
| account NAME | Authentication status, type and plan without email |
| models NAME | Visible models with supported and default reasoning efforts |
| limits NAME or --all | Default and per-ID windows, Unix seconds and UTC renewal times |
| usage NAME | Token summary and daily counts where supported |
| mcp list | Shared catalog names only |
| mcp preview/sync NAME | Inspect or apply managed MCP inheritance, external references rejected |
| mcp include/exclude NAME SERVER | Legacy compatibility only. Keep normal operations global |
| mcps NAME | Live server names and authentication status |
| yolo NAME [on --confirm or off or --clear] | Legacy boolean response. Activation now requires explicit --confirm, including dry-run. Off enforces Standard. Clear inherits. |
| model NAME [ID or --clear] | Read, set or clear the model for future runs |
| effort NAME [LEVEL or --clear] | Read, set or clear reasoning effort (none, minimal, low, medium, high, xhigh, max, ultra, persistent). Choose a supported effort from models NAME |
| rename OLD NEW | Change name, keep ID, home, default and bindings. Both daemon slots must be inactive. Use --dry-run first. |
| rollback NAME ID | Unregister an imported profile after checking the ID and absence of bindings, default, exclusions or active daemon |
| remove NAME | Unregister without deleting files. Removes bindings and clears its default |
| default [NAME or --clear] | Read or change default for CodXS only |
| bind NAME [PATH] | Set a binding on an existing directory |
| unbind [PATH] | Remove an exact binding |

## Sharing and diagnostics

Workspace labels never select a login. Use a registration ID where supported or pass the exact registration name. Managed destinations are included by default. The status field `excluded` lists managed exclusions. Removing a destination from distribution leaves existing copies intact. A group never authorizes copying authentication or sessions. Source sharing reads local definitions and skips managed copies. New installations enable sharing, all three resource types and automatic sync. The first managed registration sets the source inside the registry lock. Clearing or removing the source suspends distribution until you choose another. Changing the default does not select a source.

CodXS checks for eligible updates when you register a workspace, launch a session or trigger a check in the UI.

- **Automatic sync** accepts validated endpoints without credential references and single-file documentation skills.
- **Review required** for new or changed commands, credential references and multi-file skills.
- **Imported workspaces** require manual sync when used as sources. External destinations require consent and a review of changes.

The JSON `approved` field records a reviewed policy. It is separate from eligibility for routine managed updates. The interface shows **Preview required** for an unreviewed policy. Turning off automatic sync leaves manual sync available. Turning off a resource stops its updates without removing copies.

Preserve external references. The interactive workspace has Accounts and Settings. Use Settings → Shared Resources for source selection, recipients and reviewed distribution. Configure the resources in Codex itself. A successful sync verifies configuration distribution only. Runtime operation, login and readiness remain unverified. Catalog administration, daemon controls and technical registration names remain available through existing commands.

Use a private native CODXS_CATALOG_HOME per OS outside all auth and profile directories. The Windows launcher sets the catalog directory. Without the variable, the library uses CODXS_HOME/shared. Review [catalog v1](CATALOG-V1.md) before implementing another adapter. Snapshot publication and per-profile reconciliation are separate. Read pending even on success. Never share credential values or automatically ingest control skills.

Account, identity, models and limits can use temporary app-server queries. Usage and mcps require an explicitly started profile daemon. Check top-level partial even on success and inspect per-profile failures before retrying. Errors may include a hint. Unavailable RPCs return code 1. Null windows and reset times are unknown. Never infer unlimited access from missing data.

### Global Instructions

Global Instructions works independently of MCP servers and skills. In **Settings → Shared Resources**, use **Copy from** and **Share with** to adjust the scope. Open **Review changes** for a preview. Use **View differences** to inspect a proposed block before applying it. Imported workspaces require explicit consent and a fresh review for updates. After you resolve an instruction conflict, check `pending` again. The same workspace may still need a decision about an MCP server or skill.

```powershell
codxs sharing source Atlas
codxs sharing instructions on
codxs sharing auto on
codxs sharing preview
codxs sharing sync REVIEW
```

Replace `REVIEW` with the preview's `review` value. JSON v1 includes the `instructions` switch, `instruction_source` and per-profile `instructions` states. Instruction text stays out of JSON. Older policies without an instructions preference require review before copying existing instructions. Use `run --no-sharing` to skip distribution for one launch.

CodXS reads the source home’s UTF-8 `AGENTS.md` and prepends a managed block to each recipient’s file. Keep personal notes below that block. A missing, empty or suspicious source pauses copying. Check the source for secrets before sharing. Detection is heuristic. Before switching to a source that has received a block, remove that block through the previous sharing policy. Ambiguous markers, unsafe links and files over 16 MiB require local attention.

Existing nonempty files stay pending until you decide how to share them, even if the source changes. For a byte-for-byte match, choose **Adopt existing instructions** and confirm. This wraps the existing text once. Undo restores the original text and keeps later personal notes. For separate personal instructions, **Share above personal instructions** preserves the entire file below the shared block. If the documents overlap, review them manually. CodXS never guesses which lines to delete. Other eligible managed destinations can continue syncing.

**Keep local changes** protects an edited block. **Restore shared instructions** requires confirmation. Turning the switch off leaves copies in place. In **Review changes**, choose **Remove or undo shared instructions** to remove a block or undo the last change while keeping later personal edits. Either action pauses updates for that recipient until you restore sharing. The private registry holds a SHA-256 integrity record and the previous file for each updated registration.

For a single reviewed operation, append one of `--adopt-instructions NAME`, `--prepend-instructions NAME`, `--keep-instructions NAME`, `--restore-instructions NAME`, `--remove-instructions NAME` or `--rollback-instructions NAME` to `sharing sync REVIEW`. Run a new preview after each operation. `--prefer-source` applies only to catalog conflicts.

[Codex loads guidance at startup](https://developers.openai.com/codex/guides/agents-md/). A nonempty global `AGENTS.override.md` takes precedence. Project instructions load separately and have a default combined limit of 32 KiB. CodXS leaves overrides and project files alone. Start a new Codex session to pick up changes.

## Response format

The sole stdout line is a JSON object. Example for an empty registry:

```json
{"version":1,"code":0,"ok":true,"dry_run":false,"partial":false,"data":{"profiles":[],"default":""}}
```

Check the process status and envelope version before consuming data. 0 means success, 1 means conflict or unavailable resource, 2 means malformed arguments or unknown operation. Failures have error instead of data. Diagnostics use stderr. Treat paths and names as private. Do not place secrets in arguments. IDs persist until removal. Reimport of the same name and directory is idempotent. Recreating a removed registration issues a new ID. An import preview can have a null ID. Save the committed ID for rollback. A repeated add, remove or rollback can return 1. Check show before retrying. Dry-run validates the registry without saving changes or creating a profile. It may create the registry directory and lock. It does not promise that subsequent filesystem writes will succeed.

For a synthetic existing directory, save its registration ID before rollback.

```powershell
codxs --json --dry-run import --home ./fixture demo
$result = codxs --json import --home ./fixture demo | ConvertFrom-Json
if ($result.ok) { codxs --json rollback demo $result.data.id }
```
