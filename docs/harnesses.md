---
title: Agent Harnesses
---
Loop runs scheduled prompts through a harness. The default harness is still Claude, and an old config with no harness fields behaves the same as before.

## Config

Global and project config can set a default harness and named profiles:

```jsonc
{
  "default_harness": "claude",
  "harnesses": {
    "claude": {
      "type": "claude",
      "bin": "claude",
      "model": "sonnet"
    },
    "codex": {
      "type": "codex",
      "bin": "codex",
      "model": "gpt-5-codex"
    },
    "opencode-openrouter": {
      "type": "opencode",
      "bin": "opencode",
      "model": "provider/model"
    }
  }
}
```

Task records can override this with:

| Field | Description |
|---|---|
| `harness` | Built-in adapter type: `claude`, `codex`, `opencode`, `pi`, or `exec`. |
| `harness_profile` | Named profile from `harnesses`. If both fields are set, the profile supplies `bin`, `model`, `args`, and `env`, while `harness` overrides the adapter type. |

Templates also accept `harness` and `harness_profile`, so loading a template creates a task with that harness metadata.

## Credentials

Credentials stay explicit and are passed only to the selected harness:

| Harness | Config/env |
|---|---|
| Claude | `claude_code_oauth_token` as `CLAUDE_CODE_OAUTH_TOKEN`, or `anthropic_api_key` as `ANTHROPIC_API_KEY` |
| Codex | `codex_api_key` as `CODEX_API_KEY`, and `codex_access_token` as `CODEX_ACCESS_TOKEN` |
| OpenCode / OpenRouter | Use the provider env expected by OpenCode, either through `envs` or the selected harness profile's `env` map. |
| Exec | Use profile `env` and `args` for custom authentication. |

Secret config fields are marked secret in the config schema. Do not put raw secrets in task prompts, task descriptions, or profile names; those are user-visible metadata.

## Built-In Harnesses

### Claude

`claude` wraps the existing Claude command builder and stream parser. It keeps the existing MCP config, model, OAuth/API-key behavior, cancellation, timeout, Docker mounts, and security gate behavior.

### Codex

`codex` runs:

```sh
codex exec --json --model <model> <prompt>
```

The parser reads Codex JSONL output and records assistant message text. Profile `args` are inserted before the prompt and support `{{mcp_config}}`, `{{model}}`, and `{{prompt}}` replacement.

### OpenCode

`opencode` runs:

```sh
opencode run --model <model> <prompt>
```

Use an OpenCode profile for provider/model selection. OpenRouter should enter through OpenCode (or another harness) rather than a core Loop provider abstraction.

### Pi

`pi` is present as an adapter shell for environments that have a stable `pi run` CLI. Treat it as experimental until the CLI contract is pinned.

### Exec

`exec` runs a custom executable profile. If no args are configured, it passes the prompt as the only argument, or uses `/bin/sh -c <prompt>` when `bin` is omitted.

Supported replacements in profile args:

| Token | Value |
|---|---|
| `{{prompt}}` | Final prompt sent to the harness. |
| `{{mcp_config}}` | Path to the generated MCP config file inside the container. |
| `{{model}}` | Profile model string. |

## Docker Image

The default agent image installs Claude, Codex, and OpenCode CLI binaries. Builds expose:

| Build arg | Default |
|---|---|
| `CLAUDE_VERSION` | `latest` |
| `CODEX_VERSION` | `latest` |
| `OPENCODE_VERSION` | `latest` |

Pin these args for reproducible production images.

## Cloud Position

Cloud v1 is single-host: run Loop on a Docker-capable VM or VPS with a persistent volume and SQLite on that host. Expose the API/MCP only behind your own authentication, VPN, or private network.

Railway-style app hosting can run a daemon container, but it does not solve Loop's main requirement: launching isolated Docker job containers against the same project filesystem and mounts. A Railway control plane plus external runner fleet is intentionally deferred.
