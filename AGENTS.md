# AGENTS.md - context for AI agents working on comet

## What this is

comet (v0.3.1) - a tiny terminal journal app for a single dedicated,
low-spec machine (32-bit friendly; the original target is a very old
laptop, but any old netbook/SBC works). Plain-text entry files, tar
backups, YAML config, Bubble Tea menu TUI. The project's prime directive
is DATA SAFETY: this app
holds a person's journal. Anything that risks data loss is a bug worse than
any feature request.

## Non-negotiable data-safety rules

- Every file creation in the codebase uses os.O_CREATE|os.O_EXCL (+O_WRONLY).
  New entries, backups, generated configs: create-only, with -2/-3 suffixes
  on name collisions. Never overwrite.
- No code path deletes, truncates, or rewrites files. `os.Remove`,
  `os.Rename`, `os.O_TRUNC`, `os.WriteFile` must not appear in non-test code.
- Editing an EXISTING entry happens in the user's own editor (the app hands
  the file to it and resumes) - the app itself only ever CREATES files.
- backup_path must differ from data_path (validated in config.Validate).
- The generator (gen.go) refuses to overwrite an existing config.
- Exception: the showcase demo tape does `rm -rf demo-bk` between runs -
  that is the demo's own setup script, not app behavior. Do not copy that
  pattern into app code.

## Layout

- main.go        - flag parsing (-c/--config, -g/--generate [PATH],
                   -v/--version), subcommands (new/list/backup/config-check/
                   version), usage text, friendly red missing-config error.
- gen.go         - interactive config generator for `-g`: one question per
                   option, Enter = default, EOF = defaults, bad input re-asked.
                   Writes via O_EXCL. expandHome() turns ~ into the home dir.
                   yamlStr() quotes values for safe YAML emission.
- gen_test.go    - 5 generator tests: EOF defaults, overwrite refusal,
                   custom answers, re-ask on bad bar item, equal-path reject.
- internal/config - Config/Bar/Menu structs, Validate() (all invariants),
                   String() for config-check, yaml loading.
- internal/journal - Store: entryPath() traversal check, uniqueName()
                   collision suffixes, PrepareNew (O_EXCL), List/parseRendered/
                   countWords, TodaysEntries, Read (read-only), EditCmd/
                   ReadCmd (tea.ExecProcess for editor + pager fallback chain
                   config -> $PAGER -> less -> cat), resolvePager.
- internal/backup  - Create(): timestamped journal-YYYYMMDD.tar via
                   archive/tar, O_EXCL, skips non-regular files, never
                   deletes old archives. List() exists but is not wired to
                   any UI yet (candidate feature).
- internal/tui   - menu.go ONLY (styles.go was deleted): raw ANSI escape
                   constants (ansiTitle/ansiOk/ansiSel/ansiHelp/ansiErr/
                   ansiBar) and plainLen() for width measurement.
- internal/bar   - status bar widgets: battery (/sys/class/power_supply,
                   space before +/- symbol, no symbol when not
                   charging/discharging), wifi (connected state via
                   /sys/class/net/<if>/carrier), clock, sysusage,
                   up (/proc/uptime, hides itself if unreadable),
                   sessiontime (time since process start, start captured
                   when the widget is built in bar.New), shared fmtDur()
                   formats two most significant units (45s, 12m30s, 1h05m,
                   3d04h).
- showcase/      - VHS terminal-GIF demo rig (see below).

## Critical implementation notes (do not "fix" these away)

- NO lipgloss in comet's code. Layout-critical output uses raw ANSI escapes
  (zero visible width by definition) and plainLen() (ANSI-stripping byte
  count; UI text is pure ASCII, so bytes == cells). History: lipgloss's
  Render/Place padded lines per-line and caused entry misalignment twice.
  lipgloss STILL appears in go.mod as `// indirect` - bubbletea's module
  graph pulls it in. That is normal; DO NOT hand-remove it (that caused an
  "updates to go.mod needed" failure under nix's -mod=readonly). Let
  `go mod tidy` be the only hand that edits go.mod.
- The View() fills width x height minus bar minus ONE SPARE ROW. The bar is
  painted to the exact terminal width; a line exactly as wide as the
  terminal makes some terminals emit a pending-wrap extra row, and an
  exactly-full view would scroll and push the bar off-screen. Body lines
  are normalized to the block width before placement (prevents the shortest
  first entry from drifting right). Menu placement honors
  menu.horizontal_align / menu.vertical_align; bar items honor
  bar.items_align.
- Version: tui.Version const ("0.3.1"), shown in the menu title and printed
  by -v/--version, deliberately - a stale build is instantly visible.
- Entry names use go time layouts: write the SHAPE you want using the
  reference date (2006 = year, 01 = month, 02 = day, 15 = hour, 04 = minute,
  05 = second), e.g. "2006-01-02_1504" -> "2026-12-13_0933".
  parseRendered has no length pre-check on purpose (variable-width formats).
- The whole tree is pure ASCII (checked). UI strings avoid arrow glyphs;
  help lines say "up/dn", "enter", "q" - the target may be a raw console
  with no fancy font or terminal emulator.

## Build / test

- ./build.sh - CGO_ENABLED=0, go vet, go test, builds ./comet
- ./build.sh -i386 - linux/386 build -> ./comet32 (targets are old machines;
  pure Go, static, no glibc)
- If you (the agent) have no Go toolchain available, say so explicitly.
  Structural checks (grep, byte reads) cannot catch compile errors like
  missing imports - gen.go once shipped with `undefined: tui` because of
  that. Every change must be compile-verified by running build.sh
  (vet + tests) on a machine that has Go.
- The deployment target never builds anything; it gets a static binary
  (e.g. comet32). That is why the project cross-builds for old/weird
  archs: any old SBC or netbook can become a typewriter.

## Nix

- flake.nix: dev shells; `nix develop .#vhs` adds vhs (ttyd/ffmpeg) + vim
  for rendering the showcase.
- The flake also builds comet via buildGoModule. When the module set in
  go.mod changes, the build fails with a vendorHash mismatch - paste the
  printed `got: sha256-...` into flake.nix and rebuild. This is expected,
  not a bug.
- If nix reports "updates to go.mod needed", the tree it is building is
  inconsistent: run `go mod tidy`, `go build ./... && go test ./...`, then
  COMMIT (nix may build the committed state, not the working tree).

## showcase/

- showcase.tape - VHS script; re-render with:
  cd showcase && nix develop ..#vhs -c vhs showcase.tape
- demo.config.yaml - relative-path demo config (data_path: demo-data)
- demo-data/ - seeded entries incl. a Y2K one (1999-12-31_2359.txt) and a
  live example of the collision suffix (2026-12-13_1203.txt + _1203-2.txt).
- showcase.gif - rendered demo (menu -> vim new entry -> read old entry ->
  continue today's entry -> backup -> tar -tf listing). ~300KB.
- demo-bk/ is created by the demo run itself and wiped between takes by the
  tape's hidden setup line.

## Config reference

data_path, backup_path, editor (config value first, $EDITOR fallback;
resolved and verified at startup, fail fast), pager (lenient: config ->
$PAGER -> less -> cat), network_config
(optional; shows a "Network settings" menu entry via tea.ExecProcess),
file_extension (blank = none), filename_format, bar.enabled/items/refresh/
items_align, menu.horizontal_align / menu.vertical_align.

## Status / pending

- v0.3.1. Published on GitHub (raccsh/comet), tag v0.3.1. Working: full
  feature set, tests (config, journal, backup, generator), showcase GIF.
- Done: LICENSE (GPL-3.0-only), git repo + push, module path
  github.com/raccsh/comet, 386 build + vet + tests verified (release.sh
  run), installer (install.sh) + release.sh.
- Pending: finish first release upload (gh release create) if not done,
  verify install.sh against the real release, arm/arm64 test runs need
  qemu-user (skipped otherwise), go mod tidy after any go.mod hand-edit.
- Known accepted limitations: no file locking (single user), no backup
  restore command, backup.List not in any UI, `~` not expanded in
  hand-written configs (the generator writes absolute paths).
