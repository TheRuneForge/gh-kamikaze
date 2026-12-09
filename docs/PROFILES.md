# Workflow profiles and optional maintenance

## Actions Lock is opt-in

Actions Lock is never run by the default workflow. Enable it directly:

```sh
gh kamikaze --action-lock
gh kamikaze -al
gh kamikaze --all --action-lock --dry-run
```

When enabled, the extension runs these commands in order:

1. `gh actions-importer update` (once per invocation; once for a batch).
2. `gh actions-lock` in each selected repository.

The Actions Lock extension creates or updates its lockfile when needed and does nothing when it is already current. The generated changes are included in the normal reviewed Git snapshot. The extension does not inspect lockfile existence or hand-write lockfiles.

## Initialize the configuration

Create the standard configuration file with all current defaults:

```sh
gh kamikaze config init
```

Use `--config PATH` to create it elsewhere. Parent directories are created as needed. The command uses exclusive file creation and refuses to overwrite an existing configuration. The generated JSON contains the `default` profile with `action_lock: false`; this is the current default because Actions Lock is opt-in.

## User-defined profiles

Profiles are named by the user in the optional JSON configuration file:

`~/.config/gh/extensions/gh-kamikaze/config.json`

Example:

```json
{
  "profiles": {
    "workflow-security": {
      "action_lock": true
    },
    "routine": {
      "action_lock": false
    }
  }
}
```

Use a profile by name:

```sh
gh kamikaze --profile workflow-security
gh kamikaze --profile routine
```

The built-in `default` profile adds no optional maintenance steps. There are no fixed profile names beyond `default`; users may define names that fit their own workflow. An alternate configuration file can be selected with `--config PATH`.

## Precedence

Settings are resolved in this order:

1. Built-in defaults.
2. The selected profile in the configuration file.
3. Explicit command-line switches.

CLI switches always win. For example, `--profile workflow-security --no-action-lock` disables Actions Lock for that run, while `--profile routine --action-lock` enables it.

The configuration file is optional. If it does not exist, only the built-in `default` profile is available. Invalid JSON and unknown profile names produce an error before repository changes.

## Other reusable behavior

- `--all` processes local repositories sequentially beneath `--root` (default `~/github`); it never clones repositories.
- One-off file operations, such as deleting selected workflow files or copying a repository-specific workflow, remain ordinary working-tree changes and are not embedded in profiles.
- Repositories without changes are skipped. Batch runs continue after individual repository failures and report completed, skipped, and failed counts.

## Safety

Profiles only select optional workflow behavior; they do not bypass the normal Git/PR safeguards. The extension does not reset, clean, force-push, overwrite branches, or silently discard working-tree changes. Review with `--dry-run` before using `--auto`.
