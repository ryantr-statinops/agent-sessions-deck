# Workspace Profiles

Workspace profiles let you declare a repeatable multi-agent session topology for a project directory (for example `planner`, `coder`, `reviewer`) without memorising vendor flags.

## Configuration

User-configured profiles live in `~/.config/asd/config.yaml` and are **trusted by default**:

```yaml
profiles:
  - version: 1
    name: triad
    path: ~/work/my-project
    sessions:
      - role: planner
        agent: claude
      - role: coder
        agent: opencode
        args: ["--model", "default"]
      - role: reviewer
        agent: codex
```

### Repo-Local Profiles & Trust Model

Repositories may include `.asd/profiles.yaml` using the same `profiles:` key. Repo-local profiles are **untrusted by default** (`Trusted: false`) and are never launched automatically when opening a directory or running ASD.

To inspect and explicitly trust a repository workspace:

```bash
asd workspace profiles --workspace /path/to/repo
asd workspace trust /path/to/repo
```

You can also declare trusted canonical paths in `config.yaml` under `automation.trusted_repo_profiles`. User-configured profiles always take precedence over repo-local definitions with the same name.

## CLI & TUI Usage

```bash
# List resolved profiles and trust state
asd workspace profiles

# Preflight validation + reviewed launch plan (no sessions started)
asd workspace start triad --dry-run

# Launch topology idempotently (reuses active role sessions)
asd workspace start triad
```

- **Idempotency**: Re-running `asd workspace start triad` detects already-active role sessions (`existing`) and only launches missing roles.
- **Partial failure**: If one role fails (for example a missing agent binary), already-started roles stay alive. Fix the issue and rerun `asd workspace start triad` to start only the remaining roles.
- **TUI**: Press `w` on the dashboard to view profile roles per workspace, or `P` to open the Workspace Profiles overlay (`d` for dry-run preview, `Enter`/`s` to start).
