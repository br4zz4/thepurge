# thepurge

Reclaims disk space by evicting caches and logs when free space drops below a
threshold. Runs on macOS (launchd) and Linux (systemd --user), as a CLI plus a
scheduled agent. Everything is dry-run by default — nothing is deleted until you
pass `--apply`.

## Install

```sh
sh -c "$(curl -fsSL https://raw.githubusercontent.com/br4zz4/thepurge/main/install.sh)"
```

The script resolves the latest release for your OS/arch, verifies it against
`checksums.txt`, and installs the binary to `~/.local/bin`. Override with:

| Variable | Meaning |
| --- | --- |
| `THEPURGE_VERSION` | pin a release, e.g. `v0.1.0` |
| `THEPURGE_INSTALL_DIR` | install elsewhere, e.g. `/usr/local/bin` |

Prebuilt tarballs for `darwin/{arm64,amd64}` and `linux/{arm64,amd64}` are on the
[releases page](../../releases). Requires Go only if you build from source:

```sh
make build && make install
```

## Quick start

```sh
thepurge doctor            # config, host access, targets
thepurge purge             # dry-run: what would be freed
thepurge purge --apply     # actually delete
thepurge service install   # run every 30 min (dry-run)
thepurge service install --apply
```

## Commands

| Command | Purpose |
| --- | --- |
| `thepurge status` | free space, threshold and last run |
| `thepurge doctor` | validate config, host access and targets |
| `thepurge purge [--apply]` | preview (default) or perform eviction of everything eligible, files and docker, regardless of the threshold |
| `thepurge run [--apply]` | one eviction pass, only when below the threshold; used by the service |
| `thepurge logs [-t] [-n N]` | last N log lines, or follow |
| `thepurge service install\|uninstall\|status` | agent management |
| `thepurge config init\|get\|set\|validate` | inspect and edit `config.yml` |
| `thepurge version` | version, commit and Go toolchain |

`service install` writes a launchd plist on macOS and a systemd user unit plus
timer on Linux, then loads it — replacing any previously loaded agent. Both
backends boot out or disable the old definition first, so the loaded job never
keeps a stale binary path. `service status` reports what the manager actually
holds, including that stale-path case.

| | macOS | Linux |
| --- | --- | --- |
| Definition | `~/Library/LaunchAgents/br4zz4.thepurge.plist` | `~/.config/systemd/user/thepurge.{service,timer}` |
| Manager | `launchctl` | `systemctl --user` |
| Logs | `~/Library/Logs/thepurge/thepurge.log` | `~/.local/state/thepurge/thepurge.log` |

## Configuration

`~/.config/thepurge/config.yml`, or whatever `THEPURGE_CONFIG` points to. Run
`thepurge config init` to generate the default for your platform:

```yaml
storage:
  volume: /
  threshold_type: percent   # percent | bytes
  threshold_value: 15       # purge when free space drops below 15%
  safety_margin_percent: 5  # stop once back above threshold + margin
  check_interval_minutes: 30
  max_bytes_per_run: ""     # optional cap per pass; empty = unlimited
scope_v1:
  delete_types: [caches, logs]
  priority_types: [logs, caches]
protection:
  respect_running_apps: true
immutable:
  check_immutable: true
retention:
  min_age_days: 7
```

`eviction_targets` lists the exact paths to evict, split into `safe_caches`,
`logs`, `volatile_apps` and `orphan_apps`. Defaults differ per platform:

| | macOS | Linux |
| --- | --- | --- |
| caches | `~/Library/Application Support/*` app caches, containers | `~/.cache`, `~/.npm/_cacache`, Slack/Code/discord caches |
| logs | `~/Library/Logs`, Slack container logs | `~/.npm/_logs`, `~/.config/Code/logs` |

`pattern` narrows a target by path component: with `pattern: "*Cache*"` on an
app data dir, only files that live inside a directory whose name matches are
evicted — not `Cookies`, `History` or `Login Data` sitting next to it. An empty
pattern (the default) means every file under the target.

Locations guarded by their own macOS privacy permission are always skipped:
media libraries (`~/Music`, `~/Movies`, `~/Pictures`), Photos, Messages, Mail,
Contacts, Calendars, Reminders, Safari history and the Apple media caches. A disk
cleaner has no business reading them, and touching them makes macOS prompt for
access it re-prompts on every new binary. `Desktop`, `Documents` and `Downloads`
are not skipped — pointing a target there is an explicit choice.

### Complete example

Every section in one file (macOS paths; validated with `thepurge config validate`).
The sections below explain each part.

```yaml
# ~/.config/thepurge/config.yml  (macOS)

storage:
  volume: /
  threshold_type: percent        # percent | size
  threshold_value: 15            # act when free space drops below 15%
  safety_margin_percent: 5       # stop once back above threshold + margin
  check_interval_minutes: 30     # how often the service wakes (also the schedule precision)
  max_bytes_per_run: ""          # optional cap per pass, e.g. 20GB; empty = unlimited

scope_v1:
  delete_types: [caches, logs]
  priority_types: [logs, caches]

protection:
  respect_running_apps: true     # skip volatile_apps while the app is open
immutable:
  check_immutable: true          # never delete immutable/append-only files
retention:
  min_age_days: 7                # default minimum file age; per-target min_age_days overrides it

logging:
  log_path: ~/Library/Logs/thepurge/thepurge.log
  notify_on_failure: true

eviction_targets:
  logs:                          # evicted first
    - path: ~/Library/Logs
      type: log
      pattern: "*"
    # Rails logs of every project and every git worktree, hourly, files older than a day
    - path: ~/workspace/acme/*/modules/*/code/log
      type: log
      min_age_days: 1
      schedule: "@hourly"
    - path: ~/workspace/acme/*/.worktrees/*/modules/*/code/log
      type: log
      min_age_days: 1
      schedule: "@hourly"

  safe_caches:                   # evicted after logs
    - path: ~/Library/Caches/go-build
      type: cache
    - path: ~/Library/Caches/Homebrew
      type: cache
    - path: ~/.cache
      type: cache
      pattern: "*"
    - path: ~/.npm/_cacache
      type: cache
    - path: ~/Library/Application Support/Code
      type: cache
      subfolders: [CachedExtensionVSIXs, Cache, CachedData]
    # Regenerable build output, once a day at 04:00 (runs on the next pass if the Mac was asleep).
    # One entry for the projects, one for their worktrees: a glob cannot make ".worktrees/*" optional.
    - path: ~/workspace/acme/*/modules/*/code/.ci-cache
      type: cache
      min_age_days: 1
      schedule: "0 4 * * *"
    - path: ~/workspace/acme/*/.worktrees/*/modules/*/code/.ci-cache
      type: cache
      min_age_days: 1
      schedule: "0 4 * * *"
    - path: ~/workspace/acme/*/modules/*/code/tmp/cache
      type: cache
      min_age_days: 1
      schedule: "@daily"
    - path: ~/workspace/acme/*/.worktrees/*/modules/*/code/tmp/cache
      type: cache
      min_age_days: 1
      schedule: "@daily"
    - path: ~/workspace/acme/*/modules/*/infra/terraform/*/envs/*/.terraform
      type: cache
      min_age_days: 7
      schedule: "0 4 * * 1"      # Mondays
    - path: ~/workspace/acme/*/.worktrees/*/modules/*/infra/terraform/*/envs/*/.terraform
      type: cache
      min_age_days: 7
      schedule: "0 4 * * 1"

  volatile_apps:                 # skipped while the app is running
    - path: ~/Library/Containers/com.tinyspeck.slackmacgap/Data/Library/Caches
      type: cache
      bundle_id: com.tinyspeck.slackmacgap
    - path: ~/Library/Containers/com.microsoft.teams2/Data/Library/Caches
      type: cache
      bundle_id: com.microsoft.teams2

  enabled_orphan_apps: []        # whole folders of uninstalled apps; manage with `config orphans.enable`

docker:
  enabled: true                  # absent or false = the phase never runs
  dangling_images: true          # docker image prune -f
  builder_cache: true            # docker builder prune -f
  unused_images: true            # also remove tagged images idle for unused_min_age_hours
  unused_volumes: false          # opt-in: remove volumes idle for unused_min_age_hours
  unused_min_age_hours: 48       # 0 = 48
  protected_images:              # globs on tags or IDs; never removed
    - "postgres:*"
    - "mirofish:*"
  colima_trim: true              # fstrim the Colima VM afterwards so the host gets the space back

hooks:                           # run with --apply only, on every pass
  pre_eviction:
    - command: docker compose -f ~/work/stack/compose.yml stop
      timeout_seconds: 60
  post_eviction:
    - path: ~/.config/thepurge/hooks/after.sh
  on_failure:
    - command: osascript -e 'display notification "thepurge failed"'
```

### Eviction targets in detail

`eviction_targets` has four lists. The list a target sits in decides how it is
treated, not when it runs:

| List | Meaning | Order | Running apps |
| --- | --- | --- | --- |
| `logs` | log files, regenerated by their writer | evicted first | not checked |
| `safe_caches` | caches and build artifacts that are safe to rebuild | after logs | not checked |
| `volatile_apps` | app data dirs of apps that may be open | after logs | skipped while the app runs (`bundle_id`, or the folder name) |
| `enabled_orphan_apps` | whole folders of uninstalled apps, opt-in via `config orphans.enable` | last | skipped if the app is installed |

Put a target where it fits: Rails logs under `logs`, a gem cache or a
`.terraform` folder under `safe_caches`. A generated folder that is not really
a cache still belongs in `safe_caches`; the list only controls priority and
app protection. Every field below works in all of the first three lists.

| Field | Meaning |
| --- | --- |
| `path` | folder to evict. `~` is expanded. `*`, `?` and `[...]` match several folders, one target per match (see globs) |
| `type` | `cache` or `log`; used for ordering and for the summary |
| `subfolders` | only these folders under `path` |
| `pattern` | only files below a path component matching this glob |
| `min_age_days` | only files at least this old; overrides `retention.min_age_days` for this target (`0` = use the global value) |
| `schedule` | cron schedule; see below |
| `bundle_id` | macOS bundle id for the running-app check (`volatile_apps`) |

Only files are deleted, never the folder itself, and only files that are not
immutable. Everything that matches is a candidate; `max_bytes_per_run` (empty
= unlimited) caps one pass.

#### Globs in `path`

`path` may contain `*`, `?` or `[...]`, matched per path segment like a shell
(`*` never crosses a `/`; there is no `**` and no `{a,b}`). Each existing match
becomes its own target with the same settings, which suits folders that come
and go, such as one directory per project or git worktree:

```yaml
- path: ~/workspace/acme/*/modules/*/code/tmp/cache              # every project and module
- path: ~/workspace/acme/*/.worktrees/*/modules/*/code/tmp/cache  # and every worktree of them
```

A glob with no match is silently skipped, so a target can be written before its
folder exists. Because a glob cannot make a segment optional, a project folder
and its `.worktrees/*` need two entries.

Prefer a glob in `path` over `pattern`. `pattern` is matched against every
component of every file below `path`, so pointing `path` at a whole workspace
with `pattern: ".ci-cache"` would walk every `node_modules` in it. A glob in
`path` goes straight to the folders it names.

#### Schedules

By default `run` only acts when free space is below `storage.threshold_value`.
A target with `schedule` also runs on its own clock, regardless of free space:

```yaml
eviction_targets:
  safe_caches:
    - path: ~/work/*/.worktrees/*/code/.ci-cache
      type: cache
      schedule: "@daily"
    - path: ~/work/*/infra/terraform/gcp/envs/*/.terraform
      type: cache
      min_age_days: 7
      schedule: "0 4 * * 1"      # Mondays at 04:00
  logs:
    - path: ~/work/*/.worktrees/*/code/log
      type: log
      min_age_days: 1
      schedule: "@hourly"
```

`schedule` is a standard 5-field cron expression, `minute hour day-of-month
month day-of-week`, with `*`, lists (`1,15`), ranges (`1-5`) and steps
(`*/15`, `0-30/10`). Day of week is `0`-`7` (`0` and `7` are Sunday). When both
day-of-month and day-of-week are restricted, either one matching is enough,
like classic cron. Aliases: `@hourly`, `@daily` (`@midnight`), `@weekly`
(Sunday), `@monthly` (day 1), `@yearly` (`@annually`, Jan 1), all at 00:00
where a time applies.

How a scheduled target runs:

- The service wakes every `storage.check_interval_minutes` (default 30). On each
  pass a scheduled target runs if its cron time fell between its last run and
  now. The schedule is therefore as precise as that interval, and a run missed
  while the machine slept happens on the next pass.
- A target that has never run is due on the first pass.
- The last run of each target is stored per target (keyed by its `path` as
  written, glob included) in `~/.local/state/thepurge/schedule.json`. Delete the
  file to make every scheduled target due again.
- Below the threshold every target runs as usual, scheduled or not, and the
  scheduled ones count as having just run.
- Above the threshold only due scheduled targets run. The docker phase and
  `on_failure` hooks are skipped, and the output says
  `above threshold — scheduled targets only`.
- `thepurge purge` evicts everything regardless of schedule and threshold.
- Dry-run (`run` without `--apply`) lists what would go and does not record a
  run.
- `thepurge config validate` rejects an invalid expression.

### Docker cleanup

```yaml
docker:
  enabled: true          # absent or false = the phase never runs
  dangling_images: true  # docker image prune -f
  builder_cache: true    # docker builder prune -f
  unused_images: false   # opt-in: also remove tagged images idle for a while
  unused_volumes: false  # opt-in: also remove volumes no container references for a while
  colima_trim: true      # after cleanup, fstrim the Colima VM so the host gets the space back
  unused_min_age_hours: 48  # idle time before an image or volume is removed (0 = 48)
  protected_images: []   # glob patterns on tags/IDs never removed, e.g. ["postgres:*", "mirofish:*"]
```

Once free space is below the threshold, a pass evicts everything eligible
(unless `max_bytes_per_run` is set) and then always runs the docker phase
(logs → caches → docker). It does not count against
`max_bytes_per_run`; freed bytes are reported separately (`docker freed:`).
With `unused_images: true` the service records, on every pass, which images
have a container (running or stopped); an image is removed only after it has
had none for `unused_min_age_hours` (default 48), counted from when
thepurge first saw it. The record lives in
`~/.local/state/thepurge/docker-images.json`, so enabling the option never
removes anything on the first pass. `unused_volumes: true` does the same for
volumes that no container references, with the record in
`docker-volumes.json` and the same `unused_min_age_hours`. Volumes hold data:
enable it only if everything in them can be recreated. The old key
`unused_images_min_age_hours` is still read and folded into
`unused_min_age_hours`. Images that are tagged and in use are never
touched. Dry-run lists the dangling IDs and the idle images that would go, and
removes nothing. A missing `docker` binary or a stopped daemon
is skipped with a warning, never an error. With `colima_trim` (default on) and a running Colima VM, `--apply` ends the
docker phase with `colima ssh -- sudo fstrim -av`: without it the VM disk file
stays large and the host never sees the space freed inside. It stops nothing; a
missing or stopped Colima is skipped silently. Networks and stopped
containers are never touched, and volumes only with `unused_volumes`.

### Hooks

```yaml
hooks:
  pre_eviction:
    - path: ~/.config/thepurge/hooks/pre.sh
      timeout_seconds: 30
  post_eviction:
    - command: docker compose up -d
  on_failure:
    - command: notify-send "purge failed"
```

Each hook has exactly one of `path` (executable file, absolute or `~/`) or `command` (run via
`sh -c`), plus an optional `timeout_seconds` (default 60; a timeout is a
failure). Hooks run only with `--apply` and on every pass, even when free space
is above the threshold. In dry-run they are listed as `would run`, not executed.

- `pre_eviction` failing aborts the pass (exit 1, nothing deleted) and fires `on_failure`.
- `post_eviction` always runs; a failure is logged and notified but keeps exit 0.
- `on_failure` fires when the pass errors, the pre hook fails, or it is below the threshold and freed nothing.

Scripts receive `THEPURGE_MODE` (`apply`/`dry-run`) and `THEPURGE_EVENT`
(`pre_eviction`/`post_eviction`/`on_failure`).

Phases not shipped in V1: notification on eviction failure, 60s polling and
SIGHUP hot-reload.

## Host access

**macOS:** TCC blocks `~/Library/Application Support` and `~/Library/Containers`
until Full Disk Access is granted. Without it `doctor` fails and most targets
resolve as unreachable. Grant it to the terminal (interactive use) and to
`thepurge` itself (launchd runs).

macOS also asks per-binary permissions ("access data from other apps") the first
time a given path touches app containers. The grant covers the launchd agent too
— it judges the binary path, not who launched it — and it survives replacing the
binary at that same path. What re-prompts is running the tool from a *different*
path (a repo build, an old copy in `/usr/local/bin`). Keep one install path,
`~/.local/bin/thepurge`, and run `thepurge purge` once from a terminal to settle
the grant before the agent needs it.

**Linux:** nothing needs to be granted. `doctor` reports whether the systemd user
session is reachable, since `service install` needs it; eviction itself works
without. User timers only fire while the user has a session — run
`loginctl enable-linger "$USER"` on a headless host.

Immutable files are detected via `UF_IMMUTABLE` flags and `com.apple.*` xattrs on
macOS, and via the `FS_IMMUTABLE_FL`/`FS_APPEND_FL` inode flags (`chattr +i`) on
Linux. Failure notifications use `osascript` on macOS and `notify-send` on Linux
(skipped when libnotify is absent).

### Stable signing (macOS)

An ad-hoc binary gets a new identity on every build, so TCC prompts again after
each `make install`. `make install` signs the binary with a code-signing
identity named `thepurge-local-signing` (override with `SIGN_IDENTITY=`) when it
exists in the login keychain, which keeps the grant across reinstalls. Create a
self-signed one with `openssl req -x509 ... -addext extendedKeyUsage=codeSigning`,
import it into the login keychain and trust it for code signing.

## Uninstall

```sh
thepurge service uninstall
rm ~/.local/bin/thepurge
rm -r ~/.config/thepurge
rm -r ~/Library/Logs/thepurge      # macOS
rm -r ~/.local/state/thepurge      # Linux
```

## Development

```sh
make build     # version from git describe --tags --always --dirty
make install   # build + copy to ~/.local/bin
make test
make vet
make fmt
```

CI runs the suite on Ubuntu and Arch (container) for every change. The macOS
job runs on every push to `main`, and on a pull request only when it touches
macOS-specific files (`*darwin*`, `internal/fsutil/`, `internal/service/`,
`config/default.go`, `go.mod`/`go.sum`, `Makefile`, `.github/`), because the
hosted macOS runners often queue for many minutes. A new push cancels the
previous run of the same ref. Releases are cut by
pushing a `v*` tag; `.github/workflows/release.yml` runs the tests and
GoReleaser builds both platforms with the tag stamped into
`internal/version.Version`.

## License

MIT — see [LICENSE](LICENSE).
