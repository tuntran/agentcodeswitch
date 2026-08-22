<div align="center">

<img src="build/appicon.png" alt="" width="112">

# acs

**One machine, several Claude accounts, isolated credentials.**

![macOS](https://img.shields.io/badge/macOS-only-111111?logo=apple&logoColor=white)
![Go](https://img.shields.io/badge/Go-1.26%2B-00ADD8?logo=go&logoColor=white)
![Claude Code](https://img.shields.io/badge/Claude%20Code-2.1%2B-D97757)
![Wails](https://img.shields.io/badge/Wails-v2.13-2F6F6B)

[Quick start](#quick-start) · [Commands](#commands) · [Isolation](#how-isolation-works) · [Shared tooling](#profiles-share-your-tooling-not-your-account) · [Model](#a-default-model-per-profile) · [Development](#development)

<img src="docs/images/quota.png" alt="The acs desktop app, Quota tab: one card per account showing 5-hour and weekly utilisation with reset times." width="840">

</div>

---

## What acs does

**Switch account instantly.** `acs per --dangerously-skip-permissions` launches `claude`
with your personal auth; credentials never mix.

**Measure what you spent.** `acs usage per` reads that profile's own transcripts and
reports tokens by project, with an API-equivalent cost.

**Show real per-account quota.** Know which account is about to burn its 5-hour or weekly
window *before* it blocks you mid-task.

macOS only (credentials live in the login Keychain). Ships as a CLI plus a Wails desktop
app built from the same `internal/` packages.

## Quick start

```sh
git clone https://github.com/tuntran/agentcodeswitch.git
cd agentcodeswitch
go build ./cmd/acs          # → ./acs, no Node needed; move it onto your PATH
```

```sh
acs add per                 # create a profile, delegates to claude auth login
acs per                     # launch Claude Code on that account
acs ls                      # profiles, identity, default model, cached quota
acs quota                   # live quota for every profile
```

For the desktop app, `make build` then `acs ui`.

## Commands

| Command | What it does |
|---|---|
| `acs add <name> [--email addr]` | create profile, delegate to `claude auth login` |
| `acs login <name>` | re-authenticate an existing profile |
| `acs link <name> [--replace]` | share skills, agents, hooks and settings with `~/.claude` |
| `acs ls` | profiles, identity, default model and cached quota — never hits the network |
| `acs <name> [claude args…]` | launch `claude` for that profile, args passed through |
| `acs quota [--json] [--force]` | live quota for every profile |
| `acs usage [source] [--json]` | token use and API-equivalent cost, per source |
| `acs doctor [--deep] [--json]` | self-check; `--deep` reads secrets (Keychain prompt) |
| `acs rm <name> [--purge]` | remove profile; `--purge` also deletes history |
| `acs ui` | launch the desktop app |

Profile names are ASCII lowercase `[a-z0-9_-]`. These names are reserved:
`add login link ls rm report quota usage ui doctor help version default`.

## How isolation works

Claude Code namespaces its Keychain item by the *literal* string in `CLAUDE_CONFIG_DIR`.
`acs` gives each profile its own config dir, so each profile gets its own Keychain item:

```mermaid
flowchart LR
    A["acs per"] -->|CLAUDE_CONFIG_DIR| B["/Users/you/.acs/profiles/per"]
    C["acs com"] -->|CLAUDE_CONFIG_DIR| D["/Users/you/.acs/profiles/com"]
    B -->|sha256 of the literal| E["Keychain item<br>Claude Code-credentials-707f7e46"]
    D -->|sha256 of the literal| F["Keychain item<br>Claude Code-credentials-…"]
```

```
default  ~/.claude       → service "Claude Code-credentials"
custom   <literal>       → service "Claude Code-credentials-<sha256(literal)[0:8]>"
```

The literal is frozen at `acs add` time and never recomputed — four ways of spelling the
same directory produce four different hashes:

```
/Users/you/.acs/profiles/per       → 707f7e46
/Users/you/.acs/profiles/per/      → d918ec9f    (trailing slash)
~/.acs/profiles/per                → 1e90f476    (unexpanded)
/Users/you/.acs/profiles/./per     → aaf91607    (uncleaned)
```

A wrong literal means Claude Code cannot find the credential and asks you to log in
again — the symptom looks like a random logout, so `acs doctor` exists to catch it.

## Profiles share your tooling, not your account

`CLAUDE_CONFIG_DIR` moves the whole configuration directory, so a profile would otherwise
start with none of your skills, agents, hooks or settings. `acs add` wires them up;
`acs link <name>` does it for a profile created before that existed.

| Scope | Files | Why |
|---|---|---|
| **Shared** by symlink from `~/.claude` | `skills/` `agents/` `commands/` `hooks/` `rules/` `plugins/` `settings.json` | one copy, no drift |
| **Per profile** | `.claude.json` `projects/` `todos/` `history.jsonl` `sessions/` caches | it belongs to the account |

Nothing is deleted. If real content is already in the way, `acs link` reports it and leaves
it; `--replace` renames it aside first and tells you where it went.

> [!WARNING]
> Sharing `settings.json` shares any secret inside it, such as an MCP `Authorization`
> header — keep a real `settings.json` in a profile you want kept separate.

MCP servers added with `claude mcp add` are written to `.claude.json`, which cannot be
shared because it also holds your account identity; declare them under `mcpServers` in
`settings.json` to share them.

`acs doctor` reports the link status and whether the first-run wizard will appear, so
neither is invisible.

## A default model per profile

Each profile can pin the model it launches with. `acs ui` → **Accounts** → the **Model**
column; the field is free text, so a model released after your build is typeable on its
first day and a wrong id fails as claude's own error, which names it. An empty field means
Claude Code chooses, which is not the same as any particular model.

### The 1M checkbox

Beside it is a **1M** checkbox, on by default. It appends Claude Code's `[1m]` suffix —
`claude-opus-4-8` becomes `claude-opus-4-8[1m]` — and turning it off gives the plain name
back, because the suffix is stored as the option and never as part of the name. Pasting
`claude-opus-4-8[1m]` into the field ticks the box instead of keeping the brackets in the
name.

`acs` appends the suffix without checking whether that model has a 1M window: it keeps no
model table, for the same reason it has no whitelist of names. Per the
[Claude Code docs](https://code.claude.com/docs/en/model-config#extended-context):

| Model | Box | Why |
|---|---|---|
| **Opus** | on | Where the box earns its place. Included on Max, Team and Enterprise; on Pro it draws on usage credits. |
| **Haiku** | off | No 1M variant, so the suffix makes the id invalid. |
| **Sonnet 5** | off | Already runs 1M natively on the Anthropic API and needs no suffix. |

### Which model wins

`acs ls` shows the effective id, suffix included, and `acs <name>` applies it by exporting
`ANTHROPIC_MODEL`. Two rules follow:

- A profile that names a model replaces one exported in your shell. A profile that does not
  leaves your shell's value alone.
- `acs per --model sonnet` still wins for that one run: the flag beats the variable.

> [!NOTE]
> This only chooses the model a session *starts* on. `/model` inside Claude Code overrides
> it for that session as usual — but confirming a pick in the `/model` picker also saves it
> to `~/.claude/settings.json`, which every profile shares by symlink. A profile that names
> a model is unaffected, because `ANTHROPIC_MODEL` outranks the `model` setting; a profile
> that names none will follow whatever `/model` last saved, from any profile.

<details>
<summary>Why the dropdown suggestions are hand-maintained</summary>

<br>

The list lives in `frontend/src/components/model-field.ts` — add a new model there and
rebuild. It is not fetched from anywhere: no endpoint returns the models an account may
use, so anything automatic would go stale without saying so. Being out of date costs one
dropdown entry, since the field takes any text.

The setting is not in the profile's `settings.json` because that file is shared by
symlink — a model written there would move every profile at once.

</details>

## Your Claude Code history is irreplaceable

`~/.acs/profiles/<name>/projects/*.jsonl` is the **only** copy of your Claude Code sessions
and transcripts for that account. Nothing can regenerate it.

> [!CAUTION]
> Never `rm -rf ~/.acs/profiles`.

- `acs rm <name>` keeps that directory and prints where it lives.
- `acs rm <name> --purge` deletes it, and makes you retype the profile name first.

## Measuring usage

`acs quota` answers *which account is about to burn its window*. `acs usage`
answers the other question: *what did I spend, and which project ate it*. That
number is not in the quota endpoint — it only exists in the JSONL transcripts
under each config dir's `projects/`, which is per-profile and never shared.

```sh
acs usage per                      # tokens and cost for one profile
acs usage default                  # the same for ~/.claude, which acs does not own
acs usage per --since 2026-08-01   # UTC dates, both bounds inclusive
acs usage per --raw                # do not fold worktrees into their parent project
acs usage --all --json             # every source, machine-readable
```

**Cost is API-equivalent, not a bill.** It is what the usage *would* cost at
published list prices. On a subscription plan you did not pay it; the figure is
for comparing profiles and projects against each other.

Three things it deliberately refuses to do:

- **It never guesses a price.** An unknown model, an unknown service tier or a
  cache tier acs does not model are reported as *unpriced*, with their token count,
  rather than billed at some neighbouring model's rate. On this machine that covers
  every `gpt-*` record another CLI wrote into `~/.claude`.
- **It never counts a response twice.** Streaming writes the same response many
  times and a forked session copies its parent's history, so raw line counts
  overstate input tokens by about 2.5× — unevenly, which reorders the ranking.
  Responses are deduplicated on `(message.id, requestId)`, keeping the last write.
- **It never folds cache reads into the total.** They run an order of magnitude
  above every other count. They are reported, separately.

Worktrees and subdirectories fold into their parent project, because the working
directory changes mid-session often enough to scatter one project across a dozen
rows. Folded rows say so; `--raw` turns it off.

`acs` reads `~/.claude` and never writes there.

## Development

### Requirements

- macOS, Go 1.26+, Node 26+ (frontend only), `claude` CLI 2.1+, `jq`
- [Wails](https://wails.io) v2.13 for the desktop app; it installs to `~/go/bin`, which is
  not on `PATH` by default:

  ```sh
  export PATH="$PATH:$HOME/go/bin"   # add to ~/.zshrc
  ```

- `golangci-lint` v2 for `make lint`

### Layout

```
main.go        Wails entry — must stay at repo root (go:embed cannot use "..")
app.go         Wails bindings, thin: they only call internal/
frontend/      must be a sibling of main.go for the embed path to resolve
cmd/acs/       CLI
internal/      business logic, pure Go, zero UI dependency
scripts/       gate spike + make check helpers
```

`cmd/acs-ui/` is impossible: `//go:embed all:frontend/dist` is resolved relative to the
`.go` file and Go forbids `..` in embed paths. See
[docs/system-architecture.md](docs/system-architecture.md) for the full picture.

### Build and check

```sh
go build ./cmd/acs      # CLI, no Node needed
wails build             # desktop .app into build/bin/
make check              # vet + lint + test + 3 repo checks
```

`make check` also runs as a pre-commit hook. The three scripts enforce invariants the type
system cannot: no Wails imports under `internal/`, ≤200 non-blank lines per Go file, and no
tokens in the cache.

<details>
<summary>Gate spike — proving isolation end to end</summary>

<br>

`scripts/spike-isolation.sh gate` proves isolation end to end: each profile reports logged
out before its own login, exactly one new Keychain item appears under the name computed
from its literal, and every credential that was already there is still authenticated as the
same account afterwards. That last check is the write side — reads are covered by a fresh
config dir reporting `authMethod=none` while the default dir is signed in.

A second account is not required. Point `--witness` at any config dir that is already
signed in to a different account and it satisfies the distinct-accounts assertion with one
interactive login:

```sh
./scripts/spike-isolation.sh gate --witness ~/.ccs/instances/personal per
./scripts/spike-isolation.sh gate --single-account per com   # no witness available
```

The script records booleans and `sha256(email)[0:8]` fingerprints, never an address.

</details>

## Notes

`/api/oauth/usage` is undocumented. When it fails, `acs` reports `unavailable` and switching
keeps working — it never shows `0%`, because a missing number is not zero. `acs` reads and
deletes Keychain items but never writes them: creating credentials is `claude auth login`'s
job.
