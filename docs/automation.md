# Opt-in Daemon Automation

ASD supports small, explicit opt-in automation triggers hosted **exclusively inside `agentd`** (never in the V1 foreground owner or via arbitrary filesystem/shell watchers). Automation is **disabled by default**.

## Configuration

```yaml
automation:
  enabled: true
  cooldown: 30s
  max_concurrent: 1
  trusted_repo_profiles:
    - /home/user/work/my-project
  rules:
    - id: open-triad
      enabled: true
      trigger: workspace.opened
      profile: triad
      mode: suggest # "suggest" (default) or "auto_start"
```

### Supported Triggers & Modes

- `workspace.opened`: Explicit ASD workspace-open event.
- `profile.requested`: Explicit profile-request event.
- `suggest` (default): Records a bounded suggestion outcome without launching sessions.
- `auto_start`: Launches the target profile only if the profile is **trusted** and passes preflight validation. Destructive actions (`stop`/`restart`/`kill`) are never executed by automation.

## Safety Guards

1. **Self-Trigger Loop Guard**: Session lifecycle events (`session.started`, `session.created`, etc.) are ignored so launching a session never re-triggers `workspace.opened`.
2. **Event-ID Deduplication & Restart Checkpoint**: Processed event IDs and `paused` state are persisted atomically in `automation_checkpoint.json`. Restarting `agentd` does not replay duplicate launches.
3. **Cooldown & Concurrency Cap**: Per-rule `cooldown` (default `30s`) and `max_concurrent` (default `1`) bound bursty trigger floods.
4. **Immediate Pause / Resume**: Pausing automation takes effect immediately and **never kills running sessions**.

## CLI Controls

```bash
asd automation status
asd automation pause
asd automation resume
asd automation trigger --type workspace.opened --workspace /path/to/repo
```
