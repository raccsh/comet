# comet

A single-binary journal for a dedicated old laptop. Plain text files in, plain text files out. No database, no cloud, no deletes.

![comet showcase](showcase/showcase.gif)

## Scope

- **One Go binary**, pure Go (no cgo), 2 dependencies (Bubble Tea, yaml.v3).
- **Plain-text entries:** one file per entry, named after a configurable go time layout; no lock-in, any text editor works.
- **Menu (TUI):** New entry, Read entry, Backup all entries, Quit, plus Continue today's entry (shown when today already has entries) and Network settings (shown when `network_config` is configured).
- **Status bar:** battery, wifi, clock, cpu/mem usage, system uptime (`up`), current session time (`sessiontime`), configurable items alignment (left/center/right). Each widget hides itself if its source file doesn't exist (e.g. battery in a VM); the session timer starts when comet starts.
- **Menu placement:** the menu block can sit left/center/right and top/center/bottom via `menu.horizontal_align` and `menu.vertical_align`.
- **Headless subcommands:** `new`, `list`, `backup`, `config-check`.
- Runs on a raw tty (no X needed) and builds for 32-bit Linux.

comet never deletes or overwrites anything. New entries and backups are created exclusively (`O_EXCL`), name collisions get a `-2`, `-3` suffix instead of an overwrite, backups are additive timestamped tars into a directory separate from the data directory, all entry paths are checked to stay inside `data_path`, and the app itself only ever creates files: editing an existing entry happens in your own editor. These invariants are enforced in code and covered by tests.

## Usage

```
comet                      # TUI menu
comet new                  # create an entry right now
comet list                 # print entries
comet backup               # write journal-YYYYMMDD-HHMMSS.tar of all entries
comet config-check         # validate and print config
comet -g [PATH]            # interactive config generator, then exit
comet -v                   # print version
```

Config lives at `~/.config/comet/config.yaml`, override with `-c PATH` / `--config PATH`. See `config.example.yaml` for all fields (data path, backup path, editor, pager, network config program, entry file extension, filename format, bar items and alignment, menu placement). Unknown keys are rejected at startup, so a typo like `filename_fromat` fails loudly instead of silently renaming your future entries. Leave `editor` empty to fall back to `$EDITOR`; whichever way it is set, it must resolve at startup.

## Install

```
go install github.com/raccsh/comet@v0.3.1      # has a Go toolchain: builds from the tagged source
nix profile install github:raccsh/comet        # NixOS: the flake is the package
```

No Go toolchain? Download a release tarball, verify it, and install the (static, libc-free) binary - or let the installer do exactly that:

```
curl -fsSL https://raw.githubusercontent.com/raccsh/comet/v0.3.1/install.sh | sh
```

The cautious way, which the installer automates anyway: download `install.sh`, read it (it is short), run `sh install.sh`. It downloads the tarball plus `SHA256SUMS`, verifies the checksum before anything is executed, and installs to `~/.local/bin` (override with `COMET_INSTALL`). It replaces only its own previous binary; your journal data is never touched. Then generate a config: `comet -g`.

`comet -g [PATH]` walks you through every option, one question each, Enter for the default, and writes a fully commented YAML config. It refuses to overwrite an existing file. Generated paths are absolute; a hand-written `~` inside the YAML is *not* expanded.

## Entry files

Entry names follow a go time layout: you write the date you want the output to look like, using the reference date as the pieces:

    2006 = year  01 = month  02 = day  15 = hour  04 = minute  05 = second

so `"2006-01-02_1504"` produces `2026-12-13_0933`, and `"02-01-2006"` produces `13-12-2026`. Full table: [pkg.go.dev/time#Time.Format](https://pkg.go.dev/time#Time.Format).

## Building

```
./build.sh                 # checks deps, runs tests, builds ./comet
./build.sh -i386           # 32-bit (linux/386) build: ./comet32
./build.sh -arm            # 32-bit ARM (linux/arm) build: ./comet-arm
./build.sh -arm64          # 64-bit ARM (linux/arm64) build: ./comet-arm64
```

Pure Go, no cgo: cross-compiling is trivial and the binary is static (no glibc). Works on any CPU from a 486 up, plus ARM boards. `GOARCH=386 go test ./...` runs the test suite as real 32-bit code on an x86-64 host (the -i386/-arm/-arm64 flags run vet and tests under the same architecture).

Nix: one flake, two dev shells. `nix develop` gives you the Go toolchain + gopls; `nix develop .#vhs` adds vhs (ttyd/ffmpeg), vim and less for rendering the showcase. `nix build` produces a static binary in `./result/bin/comet`. (`nix run` starts the TUI directly, but that is only useful once you have a config - see Usage.)

## Layout

```
main.go                       flags + subcommands
gen.go                        interactive config generator (-g)
internal/config/config.go     YAML load + validation
internal/journal/journal.go   create/list/read entries (safety core)
internal/backup/backup.go     tar backups
internal/bar/bar.go           status bar widgets
internal/tui/menu.go          Bubble Tea menu
config.example.yaml           all config fields, commented
showcase/showcase.tape        vhs script for the demo gif
showcase/demo.config.yaml     config used by the showcase
flake.nix                     nix: package + dev shells (vhs toggle)
```

## Re-rendering the showcase

The demo GIF is rendered with [VHS](https://github.com/charmbracelet/vhs). From the repo root:

```
cd showcase
nix develop ..#vhs -c vhs showcase.tape
```

Entering the `.#vhs` shell builds comet from the current source tree (cached) and puts it on `PATH`, next to vhs (ttyd/ffmpeg), vim (the demo editor) and less (the demo pager) - no separate build step needed. The tape first wipes `demo-bk/` and recreates `demo-data/` from the pristine `demo-seed/`, then drives comet against that demo journal (via `demo.config.yaml`), so your real entries never appear in the recording. The output is written to `showcase/showcase.gif`, which is what the README embeds.

## License

comet is free software: GNU GPL version 3 only. Anyone who distributes it, modified or not, must pass on the source code under the same license. See `LICENSE`.
