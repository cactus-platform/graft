# Graft

A version manager for command-line programs, written in Go. It is the `cactus` command of
[Cactus](https://github.com/cactus-platform/cactus), and a library to give your own program the same.

## Using it with Cactus

On macOS and Linux:

```sh
curl -fsSL https://raw.githubusercontent.com/cactus-platform/graft/main/install.sh | sh
```

[The script](install.sh) checks the download, puts `cactus` in `~/.local/bin` (or `$CACTUS_INSTALL_DIR`) and installs the
latest CLI. On Windows, or by hand: download the archive for your system from the
[releases](https://github.com/cactus-platform/graft/releases/latest), put the `cactus` in it on your `PATH`, in the
place of an older one, and run `cactus update`.

| Command | Does |
|---|---|
| `cactus update` | installs the latest version and makes it the default |
| `cactus update 1.2.0` | installs this one; `1.2` is the newest that begins with it |
| `cactus update --from-api` | installs what the platform recommends, for this platform |
| `cactus update graft` | updates Graft itself |
| `cactus use 1.2.0` | makes an installed version the default |
| `cactus versions` | lists the installed versions; `--remote` the released ones, `--json` for programs |
| `cactus uninstall 1.2.0` | removes a version that nothing uses |

With `--profile` or `--api`, `update` and `use` choose the version for one platform only, and
`cactus use default --profile <name>` undoes it. What comes first wins:

1. `$CACTUS_VERSION`
2. the version pinned for the platform in use
3. the default

Versions are in `~/.local/share/cactus/versions` (or below `$XDG_DATA_HOME`, or `%LOCALAPPDATA%` on Windows),
and the choices in `~/.config/cactus/graft.json`. Downloads are checked against the checksums of their
release: that finds damage, but does not protect from a forged release.

## Building on it

```go
package main

import (
	"github.com/cactus-platform/graft"
	"github.com/cactus-platform/graft/cambium"
	"github.com/cactus-platform/graft/source"
)

func main() {
	cambium.Main(graft.New(graft.Config{
		Name:   "mytool",
		Source: source.GitHub{Repo: "me/mytool", TagPrefix: "v"},
	}))
}
```

That is a complete version manager for `mytool`. A release needs archives named
`mytool_1.2.0_linux_amd64.tar.gz` (`.zip` for Windows) and a `checksums.txt`, as GoReleaser can make.

| Package | For |
|---|---|
| [`graft`](graft.go) | the version manager, from one `Config` |
| [`graft/cambium`](cambium) | middleware for any command line, like that of `net/http` |
| [`graft/source`](source) | where versions come from: GitHub, or your own `Source` |

[`examples/mytool`](examples/mytool) is a complete program with a source of its own.

## Development

```sh
go test ./...
```

[GLOSSARY.md](GLOSSARY.md) has the terms, and [docs/adr](docs/adr) the decisions. To change Graft together with
[Saguaro](https://github.com/cactus-platform/saguaro), join them with a `go.work` file, which git ignores.
semantic-release publishes from `main`, from [conventional commits](https://www.conventionalcommits.org).

[MIT](LICENSE)
