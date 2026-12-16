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

Create both configuration files with all current defaults:

```sh
gh kamikaze config init
```

Configuration is always created in the standard per-user directory (`~/.config/gh/extensions/gh-kamikaze/`). The command uses exclusive file creation and refuses to overwrite an existing configuration. The command creates `config.json` and the companion `gh-kamikaze.conf`. The JSON file is the normalized representation used by the extension; the .conf file is the human-editable layer. Both contain the default profile with Actions Lock disabled.

## User-defined profiles

Profiles can be named in either configuration layer. The human-editable file is located at:

`~/.config/gh/extensions/gh-kamikaze/gh-kamikaze.conf`

Example:

```ini
# Enable Actions Lock for this profile.
PROFILE.workflow-security.ACTION_LOCK=true

# Keep Actions Lock disabled for routine maintenance.
PROFILE.routine.ACTION_LOCK=false
```

The same profile values are stored in `config.json` as JSON under `profiles`.

Use a profile by name:

```sh
gh kamikaze --profile workflow-security
gh kamikaze --profile routine
```

The built-in `default` profile adds no optional maintenance steps. There are no fixed profile names beyond `default`; users may define names that fit their own workflow. 

## Precedence

Settings are resolved in this order:

1. Built-in defaults.
2. The selected profile in the configuration file.
3. Explicit command-line switches.

CLI switches always win. For example, `--profile workflow-security --no-action-lock` disables Actions Lock for that run, while `--profile routine --action-lock` enables it.

Both files are optional. If neither exists, built-in defaults are used. If only one exists, the missing companion file is generated from it. If both exist but contain different values, the extension asks the user to choose: 1) import .conf into JSON, 2) export JSON into .conf, or 3) cancel. Ctrl+C also cancels. No source is chosen automatically. Missing defaults are added with an informational message; invalid values produce an error instead of being silently replaced. In interactive mode, an invalid boolean value offers `true`, `false (default)`, or cancel. Whitespace around `=` is optional, and values may be unquoted, single-quoted, or double-quoted. Full-line and trailing `#` comments are supported. Existing comments are preserved when .conf is updated.

## Script and quiet modes

- Prompts are automatically disabled when standard input is not a terminal; scripted or redirected runs never wait for configuration input.
- `--no-interactive` explicitly disables all prompts. If a decision is required, the command exits with an error.
- `--quiet` and `--silent` are aliases: they disable prompts and informational output. Errors remain visible on stderr.
- `--use-default` resolves missing, invalid, or conflicting configuration values using the setting's default. Conflicting boolean values resolve to `false` (the current default).
- Structural errors (malformed JSON, invalid configuration structure, and file read/write errors) remain fatal; defaults must not hide them.
- `--use-default` does not approve committing, pushing, or creating a PR. Use `--yes` separately for unattended execution.

Examples:

```sh
gh kamikaze --no-interactive --yes
gh kamikaze --quiet --use-default --yes
```

## Other reusable behavior

- `--all` processes local repositories sequentially beneath the fixed `~/github` directory; it never clones repositories. A caller cannot redirect discovery to an arbitrary filesystem path.
- One-off file operations, such as deleting selected workflow files or copying a repository-specific workflow, remain ordinary working-tree changes and are not embedded in profiles.
- Repositories without changes are skipped. Batch runs continue after individual repository failures and report completed, skipped, and failed counts.

## Safety

Profiles only select optional workflow behavior; they do not bypass the normal Git/PR safeguards. The extension does not reset, clean, force-push, overwrite branches, or silently discard working-tree changes. Review with `--dry-run` before using `--auto`.
