# tspp

Go TUI wrapper for [task-spooler (tsp)](https://viric.name/soft/ts/): table view with arrow or `j/k` navigation, full command preview, clipboard copy, refresh, and task removal.

## Demo

![tspp demo](docs/demo.gif)

## Requirements

- Go ≥ 1.21
- `tsp` on PATH
- Terminal compatible with `tcell` / `tview`

## Install

From the project directory:

```bash
go install ./cmd/tspp
```

Or directly from GitHub:

```bash
go install github.com/xx025/tspp/cmd/tspp@latest
```

## Build

```bash
go build ./cmd/tspp
```

## Build `.deb`

Install `nfpm` once:

```bash
go install github.com/goreleaser/nfpm/v2/cmd/nfpm@latest
```

Build the Debian package:

```bash
./scripts/build-deb.sh
```

Or build a specific version:

```bash
./scripts/build-deb.sh 0.2.0
```

This produces a file like `dist/tspp_0.2.0_linux_amd64.deb`.

The package declares `task-spooler` as a dependency, so installing with `apt` will also install it automatically:

```bash
sudo apt install ./dist/tspp_0.2.0_linux_amd64.deb
```

If you use `dpkg -i`, dependencies are not resolved automatically, so prefer `apt install ./...deb`.

## Test

```bash
go test ./...
```

## Usage

- `tspp` — Show the `tsp` queue in a TUI.
- `tspp <any args>` — Forward args directly to `tsp` such as `tspp -S`, `tspp 1`, `tspp -w`.
- `tspp --version` — Print the tool version.

## Keys

- `↑ / ↓` or `j / k` — Change selection
- `c` — Copy the full command of the selected task
- `x` or `Ctrl-K` — Kill the selected task with `tsp -k <id>`
- `v` — Show full job output with `tsp -c <id>`
- `i` — Show job info with `tsp -i <id>`
- `o` — Show output file path with `tsp -o <id>`
- `P` — Show job PID with `tsp -p <id>`
- `u` — Move the selected queued task to the front with `tsp -u <id>`
- `Delete` — Kill if needed and remove the selected task
- `C` — Clear finished jobs with `tsp -C`
- `K` — Stop the task-spooler server with `tsp -K`
- `p` — Refresh the queue
- `?` — Show the built-in command help
- `q` or `Enter` — Quit
