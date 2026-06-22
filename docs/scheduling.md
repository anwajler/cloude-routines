---
title: Automation Scheduling
---
Cloude Routines includes a built-in automation scheduler that executes agent prompts on a recurring, one-time, manual, or run-now basis. Automations are stored in the existing `scheduled_tasks` database table for compatibility, polled on a timer, and executed inside Docker containers.

See also: [Configuration Reference](configuration.md) for `poll_interval_sec` and legacy `task_templates` config fields. [Docker Container Lifecycle](containers.md) for how automation containers are created. [Agent Harnesses](harnesses.md) for Claude, Codex, OpenCode, Pi, and custom executable runners.

---

## Automation Types

Each automation has a `type` that determines how its `schedule` field is interpreted.

### Cron (`"cron"`)

Standard 5-field cron expressions, parsed by [robfig/cron](https://github.com/robfig/cron).

| Field | Values |
|---|---|
| Minute | `0-59` |
| Hour | `0-23` |
| Day of month | `1-31` |
| Month | `1-12` or `JAN-DEC` |
| Day of week | `0-6` or `SUN-SAT` |

Examples:
```
* * * * *        # every minute
0 17 * * *       # daily at 5:00 PM
0 9 * * MON-FRI  # weekdays at 9:00 AM
*/15 * * * *     # every 15 minutes
0 0 1 * *        # first day of each month at midnight
```

After each execution, the next run time is computed using `sched.Next(now)`.

### Interval (`"interval"`)

Go duration strings. The next run is calculated as `now + duration` after each execution.

Examples:
```
5m       # every 5 minutes
30m      # every 30 minutes
1h       # every hour
2h30m    # every 2 hours 30 minutes
24h      # every 24 hours
```

### Once (`"once"`)

RFC3339 timestamps for single-execution automations. The automation is automatically disabled (`enabled = false`) after execution.

Examples:
```
2026-03-15T14:30:00Z          # UTC
2026-03-15T10:30:00-04:00     # with timezone offset
```

In the desktop UI, "once" automations use a native date-time picker (stored as RFC3339 UTC) rather than a raw timestamp field.

### Manual (`"manual"`)

Manual automations have **no schedule** and are never run by the poller. They exist as a saved prompt that you trigger on demand: "Run now" in the desktop Automations panel, `run_automation_now` in MCP, or `POST /api/automations/{id}/run`. The `schedule` field is ignored (stored empty) and `next_run_at` is unused; listings show "on demand" instead of a next-run time.

Use a manual automation for an on-demand routine you re-run periodically by hand (e.g. "summarise open notes") without committing to a fixed cadence.

---

## Automation Lifecycle

### 1. Create

Automations are created via:
- **Desktop app**: the global Automations surface.
- **HTTP API**: `POST /api/automations`.
- **MCP tools**: `create_automation`.
- **Legacy slash commands**: `/loop schedule` with `type`, `schedule`, and `prompt` options.
- **Legacy templates**: `/loop template-add` loads a pre-defined template from config.

On creation:
- `calculateNextRun` computes the first `next_run_at` based on the automation type and schedule.
- The automation is stored in the database with `enabled = true`.

### 2. Poll

The scheduler runs a polling loop at a configurable interval (default 30 seconds, set via `poll_interval_sec`).

Each tick:
1. Queries the database for automations where `next_run_at <= now AND enabled = true AND running = 0`.
2. Executes each due automation sequentially.

Automations that are already executing (`running = 1`) are excluded from the query, preventing the scheduler from re-triggering a long-running automation.

#### Stale-running sweep on startup

`TaskScheduler.Start` runs `Store.ResetStaleRunningTasks(ctx)` before the first poll tick (`internal/scheduler/scheduler.go:73`). The defer that clears `running = 0` after a run fires inside `executeAndLog`, so a process killed mid-run (OOM, SIGKILL, panic, daemon restart) leaves rows flagged `running = 1` that would otherwise be permanently invisible to `GetDueTasks`. The sweep clears those flags, logs the count at warn level (`reset stale running tasks from prior daemon run`), and lets the next tick pick the rows back up.

The orchestrator does the same thing for chat messages — `Store.ResetStaleRunningMessages(ctx)` is called from `serve.go` during daemon startup and broadcasts the cleared `msg_id`s on `messages.processed` so the chat UI clears any "processing" pills that would otherwise remain stuck after an unclean shutdown.

### 3. Execute

For each due automation:
1. The automation is atomically claimed via `UPDATE ... SET running = 1 WHERE id = ? AND running = 0`. If `RowsAffected = 0`, another execution (e.g. a concurrent "Run Now") already claimed it and execution is skipped. This prevents concurrent runs even under race conditions.
2. A deferred release (`running = 0`) is registered so the flag is always cleared when execution finishes.
3. A `TaskRunLog` record is inserted with status `"running"`.
4. The automation executor retrieves the channel from the database to get the session ID and work directory.
5. If the automation has `worktree = true`, a git worktree is created (see [Worktree Isolation](#worktree-isolation) below).
6. An `AgentRequest` is built with:
   - The automation's prompt as a user message. If `update_before_run` is enabled and `origin_branch` is set, git fetch/rebase instructions are prepended to the prompt.
   - A system prompt instructing the agent NOT to use `send_message`, `create_thread`, or `create_channel` MCP tools (responses are delivered automatically). The agent **may** use `queue_message` to enqueue a follow-up prompt for itself in the automation's thread.
   - If `auto_delete_sec > 0`, the system prompt also instructs the agent to prefix "nothing to report" responses with `[EPHEMERAL]`.
   - For subsequent local-platform runs (thread already exists), the agent is registered under the thread's channel ID so the stop button in the thread view works.
7. The run's cancel function is registered in the orchestrator's `activeRuns` map, enabling the stop button and `/loop stop` command to cancel a running automation.
8. The agent runs inside a Docker container (see [Containers](containers.md)).
9. The run log is updated to `"success"` or `"failed"` with the response or error text.

### 4. Update Next Run

After execution, the next run is determined by automation type:

| Type | Behavior |
|---|---|
| `cron` | `next_run_at` set to the next matching time via the cron parser. |
| `interval` | `next_run_at` set to `now + duration`. |
| `once` | Automation is disabled (`enabled = false`). No further runs. |

---

## Legacy Scheduled Workflows

Workflow-backed scheduled tasks remain for compatibility with upstream Loop data and config, but they are not part of the primary v1 Cloude Routines UI or default MCP surface. When `workflow_name` is set on the stored scheduler row, the executor delegates to `workflow.Engine.StartRun` instead of launching an agent in a Docker container.

### Creating a Workflow Task

Use the legacy task API/MCP aliases and provide `workflow_name` instead of (or in addition to) `prompt`:

```jsonc
// Via deprecated MCP tool
schedule_task({
  "schedule": "0 9 * * MON-FRI",
  "type": "cron",
  "workflow_name": "validate",
  "workflow_inputs": "{\"branch\": \"main\"}"
})
```

The v1 Automations UI does not expose the workflow picker; use config/API compatibility paths only when maintaining old workflow-backed schedules.

| Field | Description |
|---|---|
| `workflow_name` | Name matching a `workflows[]` entry in config. When set, the task runs the workflow instead of an agent prompt. |
| `workflow_inputs` | JSON object of inputs passed to `StartRun`. Must match the workflow's `inputs` definition. |

### Execution

When a workflow task fires:

1. The executor detects `workflow_name != ""` and branches early, skipping agent setup (worktree, session, streaming).
2. If `workflow_inputs` is set and not `"{}"`, it is parsed as `map[string]string`.
3. `workflow.Engine.StartRun` is called with the workflow name, channel ID, directory path, and inputs.
4. The returned run ID is recorded as the task run log's response text (e.g. `"workflow run started: wfr-abc123"`).
5. The workflow run executes asynchronously — the scheduler does not wait for workflow completion.

The row can be edited to change `workflow_name` or `workflow_inputs` via the deprecated `edit_task` MCP tool or `PATCH /api/tasks/{id}` compatibility endpoint.

See also: [Workflows](workflows.md) for the full workflow engine documentation.

---

## Automation Run Threads

Automation execution streams output to a thread.

### Thread Reuse (Local Platform)

On the local platform (Electron app), recurring automations (`cron`/`interval`) reuse the same thread across executions:

1. **First execution**: A new thread is created and its ID is stored in the automation's `thread_id` column.
2. **Subsequent executions**: Messages are posted to the existing thread instead of creating a new one.
3. **Once automations**: Always create a fresh thread (no reuse).

On Discord/Slack, a new thread is created for each execution (platform threads are ephemeral notification threads).

### Thread Naming

Thread names differ by platform:

| Platform | Format | Example |
|---|---|---|
| **Discord/Slack** | `⏱ task #<ID> (<schedule>) <prompt>` | `⏱ task #42 (*/5 * * * *) Check for new deployments...` |
| **Local** | `task #<ID> (<schedule>) <prompt>` | `task #42 (5m) Check for new deployments...` |

- The schedule is wrapped in backticks to prevent Slack/Discord markdown from mangling cron asterisks.
- The full string is truncated to 100 characters.
- The Electron sidebar shows a clock SVG icon for automation run threads (currently detected by the legacy `task #` prefix).

### Thread Lifecycle

1. **First streaming turn**: A thread is created via `CreateSimpleThread` (no bot @mention to avoid re-triggering the agent).
2. **Subsequent turns**: Messages are sent to the thread.
3. **Final response**: Sent to the thread (or channel if thread creation failed). Duplicate detection prevents re-sending the last streamed turn.
4. **Thread channel record**: A DB channel record is upserted for the thread, inheriting the parent channel's guild, directory, platform, session, and permissions. For worktree automations, the thread's `dir_path` is set to the worktree path and `worktree = true`.
5. **Permission users invited**: All RBAC owner and member users are invited to the thread.
6. **UI notification**: A `channel_created` event is broadcast so the Electron app sidebar refreshes.

If thread creation fails, the executor falls back to sending messages directly to the parent channel.

### Sub-Thread Resolution

When an agent running inside an automation thread (sub-thread) creates or lists automations, the API automatically resolves the channel up to the parent thread. This ensures automations are always associated with the correct parent rather than being nested deeper.

---

## Worktree Isolation

Automations with `worktree = true` run the agent in an isolated git worktree so changes do not affect the main working directory.

### How It Works

1. **First run** (no `thread_id` yet):
   - The executor determines the base branch: if `origin_branch` is set on the automation, that value is used; otherwise, the current branch is auto-detected via `git rev-parse --abbrev-ref HEAD` and persisted to `origin_branch` for future runs.
   - A new worktree is created at `{dir_path}/.worktrees/task-{id}-{hex}` on branch `worktree/task-{id}-{hex}`.
   - The worktree's `.loop/config.json` is seeded with `extra_dirs` pointing back to the parent project.
   - The parent channel's session file is copied so `--resume --fork-session` works.
   - The agent runs in the worktree directory instead of the channel directory.

2. **Subsequent runs** (recurring automations with existing `thread_id`):
   - The executor looks up the thread's channel record and reuses its `dir_path`, which already points to the worktree from the first run.
   - If `update_before_run` is enabled and `origin_branch` is set, the executor prepends git update instructions to the user prompt: `git stash` → `git fetch origin {branch}` → `git rebase origin/{branch}` → `git stash pop`. This keeps the worktree up to date with the latest upstream changes.

3. **Thread record**: The thread channel created on first run has `worktree = true` and its `dir_path` set to the worktree path.

### Requirements

- The channel's `dir_path` or automation `workdir` must be a git repository. If `git rev-parse` fails (e.g. the directory is not a git repo), the automation fails with a descriptive error.
- Detached HEAD is supported -- the executor falls back to the commit hash when `rev-parse --abbrev-ref HEAD` returns `"HEAD"`.

### Config Inheritance

Automations running in a worktree directory use a three-layer config merge: **global -> parent project -> worktree**. This ensures settings like `claude_model`, `mounts`, and `mcp_servers` configured in the parent project's `.loop/config.json` are inherited automatically.

Because the worktree's seeded config sets `extra_dirs` to the parent project path, the parent project's own `extra_dirs` are **unioned** with the worktree's (rather than replaced), so the worktree mounts the same extra roots as the parent channel.

This applies in two cases:
- **`worktree = true` automations**: The executor sets the parent channel's `dir_path` as the config parent.
- **Automations scheduled from a worktree channel** (even with `worktree = false`): The executor resolves the worktree channel's parent and uses its `dir_path` for config inheritance.

Without this, an automation on a worktree channel would only load `global -> worktree`, and since worktree configs typically only contain `extra_dirs`, settings like `claude_model` from the parent project would be lost.

### UI Restrictions

The worktree checkbox in the Automations panel is only shown when:
- The channel is **not** itself a worktree thread (worktree threads already run in isolation).
- The channel has a **git repository** (non-empty branch detected).
- In the global Automations panel, the worktree checkbox is hidden for automations belonging to worktree channels.

---

## Automations Panel

![The Automations panel listing a scheduled cron automation with its next-run time](static/images/features/tasks-panel.png)

The Automations panel (`tasks` panel type, singleton for compatibility) provides a GUI for managing scheduled automations. The global Automations surface is the default v1 home screen; a scoped panel can still be added to channel layouts from the panel menu.

Selecting an automation and pressing **Run Now** triggers it immediately; the run opens as its own thread under the channel, which you can open from the sidebar to watch the agent work.

![A manually-triggered automation run opened as its own thread under the project](static/images/features/task-thread.png)

### Layout

The panel is split into two resizable panes:

- **Left pane** (200-500px): Automation list with a `+` button to create automations and a count header.
- **Right pane**: Automation detail view showing the selected automation's full details, action buttons, and run history.

### Create Form

Clicking `+` opens an inline form at the top of the automation list with fields for:
- **Name** and **Description**
- **Working directory** on the global Automations surface
- **Type** selector (Cron / Interval / Once / Manual)
- **Schedule** expression (placeholder adapts to the selected type)
- **Harness**, **Harness profile**, and **Model**
- **Prompt** textarea
- **Worktree** checkbox (only shown for non-worktree channels with a git repo)
- **Origin branch** text field (shown when worktree is checked; leave blank for auto-detection)
- **Update before run** checkbox (shown when worktree is checked; prepends git rebase instructions)
- **Auto-delete** delay in seconds

### Automation Detail View

Selecting an automation shows:
- Automation ID, type badge (color-coded), worktree badge if enabled, and origin branch
- Schedule expression and full prompt text
- Update-before-run indicator when enabled
- Next run time (relative) when enabled
- Auto-delete delay when configured
- **Enable/Disable** button to toggle the automation
- **Edit** button to open an inline edit form
- **Delete** button to permanently remove the automation

### Run History

Below the task details, a scrollable list shows all `TaskRunLog` entries with:
- Status indicator (green = success, red = failed, yellow = running)
- Relative timestamp
- Error text (on failure)
- Response text preview (truncated to 200 chars)

### Real-Time Updates

The panel subscribes to the event stream and refreshes the automation list on any `task.*` event. Run history refreshes on `task.run_completed` events.

---

## Auto-Deletion

Automations with `auto_delete_sec > 0` support ephemeral execution:

### Ephemeral Marker

The agent is instructed to prefix responses with `[EPHEMERAL]` when there is nothing meaningful to report. The marker is:
- Stripped from the response text before delivery.
- Stripped from streaming turns before the stream tracker records them.

### Deletion Flow

When `auto_delete_sec > 0` and a thread was created:

1. If the response contains `[EPHEMERAL]`:
   - **Discord/Slack**: The thread is renamed, replacing `⏱` with `💨` (puff emoji) to visually indicate ephemeral status.
   - **Local**: The thread name is prefixed with `[ephemeral]`. The Electron sidebar shows an undo-arrow SVG icon.
2. A `time.AfterFunc` is scheduled with the configured delay.
3. After the delay, the thread is deleted via `bot.DeleteThread` and a `channel_deleted` event is broadcast to the UI.

This allows heartbeat-style automations to create threads that auto-clean when there is nothing to report.

---

## Legacy Task Templates

Templates are pre-defined scheduler configurations in the global config. They remain as a compatibility path for slash commands and config-driven setup.

### Template Fields

| Field | Description |
|---|---|
| `name` | Unique identifier. Used by `/loop template-add` and for deduplication. |
| `description` | Shown in `/loop template-list` output. |
| `schedule` | Cron expression, Go duration, or RFC3339 timestamp. |
| `type` | `"cron"`, `"interval"`, `"once"`, or `"manual"`. |
| `prompt` | Inline prompt text. |
| `prompt_path` | File path resolved as `~/.loop/templates/{prompt_path}`. |
| `worktree` | Run the agent in an isolated git worktree (default: `false`). |
| `origin_branch` | Base branch for worktree automations. Auto-detected from parent repo on first run if not set. |
| `update_before_run` | When `true`, prepends git fetch/rebase instructions to the prompt before each run. |
| `auto_delete_sec` | Auto-delete delay for the automation's thread. |

### Prompt Resolution

Exactly one of `prompt` or `prompt_path` must be set:

- **`prompt`**: The text is used directly as the automation prompt.
- **`prompt_path`**: The file at `~/.loop/templates/{prompt_path}` is read and its contents used as the prompt. This allows long, detailed prompts to be maintained as separate files.

Setting both or neither is an error.

### Template Loading

When `/loop template-add` is invoked:
1. The template is looked up by name in the config's `task_templates` array.
2. A check ensures no scheduler row with the same `template_name` already exists in the channel (prevents duplicates).
3. The prompt is resolved via `ResolvePrompt`.
4. A new `ScheduledTask` is created with the template's settings and `template_name` set for tracking.

Templates can also carry `harness` and `harness_profile`; those fields are copied onto the created automation. If they are omitted, the automation uses the configured default harness, which is `claude` unless changed.

### Template Merging (Project Config)

Project configs can define their own `task_templates`. Templates are merged by name:
- If a project template has the same `name` as a global template, the project version replaces it.
- New template names are appended to the list.

---

## Automation Management Commands

The preferred MCP tools are `create_automation`, `list_automations`, `get_automation`, `update_automation`, `delete_automation`, and `run_automation_now`. Slash commands keep their legacy `task` names for compatibility.

### Create

```
/loop schedule type:<cron|interval|once|manual> schedule:<expression> prompt:<text> [worktree:<true|false>] [origin_branch:<branch>] [update_before_run:<true|false>]
```

Creates a new automation. The scheduler calculates `next_run_at` and enables the automation immediately. Set `worktree: true` to run it in an isolated git worktree (see [Worktree Isolation](#worktree-isolation)). Optionally set `origin_branch` to pin the base branch (otherwise auto-detected on first run) and `update_before_run: true` to prepend git rebase instructions before each execution.

### List

```
/loop tasks
```

Lists all automations for the current channel with their ID, type, status (enabled/disabled), schedule, prompt (truncated to 80 chars), next run time (as relative duration), and auto-delete setting if configured.

### Show

```
/loop task task_id:<id>
```

Shows full details of a single automation: type, schedule, status, next run, template name (if from a template), auto-delete setting, and the complete prompt text.

### Cancel

```
/loop cancel task_id:<id>
```

Permanently deletes an automation from the database.

### Toggle

```
/loop toggle task_id:<id>
```

Flips an automation's enabled state. Disabled automations are skipped during poll cycles but remain in the database.

### Edit

```
/loop edit task_id:<id> [schedule:<expr>] [type:<type>] [prompt:<text>] [worktree:<true|false>] [origin_branch:<branch>] [update_before_run:<true|false>]
```

Updates one or more fields of an existing automation. If `schedule` or `type` changes, `next_run_at` is recalculated. At least one field must be provided.

### Load Template

```
/loop template-add name:<template_name>
```

Creates an automation from a configured template. Prevents duplicate loading of the same template in a channel.

### List Templates

```
/loop template-list
```

Shows all configured templates with their name, type, schedule, and description.

---

## Poll Interval

The scheduler polls the database on a fixed interval, configured via `poll_interval_sec` (default: 30 seconds). This means:

- Automations may execute up to `poll_interval_sec` seconds after their scheduled time.
- Very short intervals (e.g. `5s`) increase database load.
- The poll loop uses `time.NewTicker` and stops cleanly on context cancellation.

---

## Run Logging

Every automation execution is recorded in a `TaskRunLog`:

| Field | Description |
|---|---|
| `task_id` | The automation that was executed. |
| `status` | `"running"`, `"success"`, or `"failed"`. |
| `response_text` | Agent response on success. |
| `error_text` | Error message on failure. |
| `started_at` | When execution began. |
| `finished_at` | When execution completed. |

The log is created with `"running"` status before execution starts and updated to the final status after the agent returns.
