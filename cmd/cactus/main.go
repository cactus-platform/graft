// Command cactus is Graft for the CLI of Cactus: it installs the versions of the
// CLI, and runs the one for the platform in use.
package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	cactus "github.com/cactus-platform/saguaro/sdk/go"
	"github.com/cactus-platform/saguaro/sdk/go/profile"

	"github.com/cactus-platform/graft"
	"github.com/cactus-platform/graft/cambium"
	"github.com/cactus-platform/graft/internal/choices"
	"github.com/cactus-platform/graft/internal/pin"
	"github.com/cactus-platform/graft/internal/versions"
	"github.com/cactus-platform/graft/source"
)

const name = "cactus"

// Version is set when a release is built.
var Version = "dev"

func main() { cambium.Main(handler("", "")) }

// handler takes the URLs of GitHub, which are empty for the real one.
func handler(api, web string) cambium.Handler {
	return graft.New(graft.Config{
		Name:       name,
		Version:    Version,
		Source:     source.GitHub{Repo: "cactus-platform/saguaro", TagPrefix: "cli/v", Name: name, API: api, Web: web},
		Self:       source.GitHub{Repo: "cactus-platform/graft", TagPrefix: "v", API: api, Web: web},
		Choose:     choose,
		Middleware: []cambium.Middleware{forPlatform},
	})
}

// global are the options that choose the platform. They are also options of the
// CLI, and can come before the name of the command.
type global struct {
	profile.Options
	given   bool // --api or --profile
	missing string
}

// split takes the options that choose the platform out of args. It does not know
// the others, which stay in rest.
func split(args []string) (g global, rest []string) {
	for i := 0; i < len(args); i++ {
		if args[i] == "--" {
			return g, append(rest, args[i:]...)
		}
		option, value, joined := strings.Cut(args[i], "=")
		var to *string
		switch option {
		case "--profile":
			to = &g.Profile
		case "--api":
			to = &g.API
		case "--token": // it does not choose the platform, but can come first too
			to = &g.Token
		default:
			rest = append(rest, args[i])
			continue
		}
		if !joined {
			if i++; i == len(args) {
				g.missing = option
				return g, rest
			}
			value = args[i]
		}
		*to = value
		g.given = g.given || option != "--token"
	}
	return g, rest
}

// platform is the platform in use, for these options.
func platform(inv *cambium.Invocation, o profile.Options) (string, error) {
	path, err := profile.Path(inv.Getenv)
	if err != nil {
		return "", err
	}
	cfg, err := profile.Load(path)
	if err != nil {
		return "", err
	}
	c, err := cfg.Choose(o, inv.Getenv)
	if err != nil {
		return "", err
	}
	return profile.Origin(c.API)
}

// choose finds the version pinned for the platform in use. When there is a
// problem with the platform the default runs, and the CLI tells about it.
func choose(_ context.Context, inv *cambium.Invocation) (string, error) {
	g, _ := split(inv.Args)
	api, err := platform(inv, g.Options)
	if err != nil {
		return "", nil
	}
	path, err := choices.Path(name, inv.Getenv)
	if err != nil {
		return "", err
	}
	c, err := choices.Load(path)
	if err != nil {
		return "", err
	}
	return c.Pins[api], nil
}

func usageErr(command, format string, args ...any) error {
	return &cambium.Error{Command: name + " " + command, Code: 2, Hint: "see: " + name + " " + command + " --help", Err: fmt.Errorf(format, args...)}
}

// forPlatform adds --profile, --api and --from-api to the commands of Graft.
// Those of the CLI pass unchanged.
func forPlatform(next cambium.Handler) cambium.Handler {
	return func(ctx context.Context, inv *cambium.Invocation) error {
		g, rest := split(inv.Args)
		if len(rest) == 0 || !slices.Contains([]string{"update", "upgrade", "use", "versions", "uninstall"}, rest[0]) {
			err := next(ctx, inv)
			if v, _ := choose(ctx, inv); v != "" && inv.Getenv("CACTUS_VERSION") == "" {
				api, _ := platform(inv, g.Options)
				err = hint(err, "", api)
			}
			return err
		}
		command := rest[0]
		if g.missing != "" {
			return usageErr(command, "%s needs a value", g.missing)
		}
		if slices.Contains(rest, "--help") || slices.Contains(rest, "-h") {
			if err := next(ctx, with(inv, rest)); err != nil || command == "versions" || command == "uninstall" {
				return err
			}
			about := "\nOptions:\n  --profile <name>  only for this platform, from cactus login\n  --api <url>       only for the platform at this URL\n"
			if command == "use" {
				about += "\n\"cactus use default --profile <name>\" lets the platform follow the default again.\n"
			} else {
				about += "  --from-api        install what the platform recommends, for this platform\n"
			}
			_, err := fmt.Fprint(inv.Out, about)
			return err
		}
		fromAPI := slices.Index(rest, "--from-api")
		if fromAPI >= 0 {
			rest = slices.Delete(rest, fromAPI, fromAPI+1)
			if command != "update" && command != "upgrade" {
				return usageErr(command, "unknown option --from-api")
			}
			if len(rest) > 1 {
				return usageErr(command, "--from-api chooses the version: give nothing else")
			}
		}
		if !g.given && fromAPI < 0 {
			return next(ctx, with(inv, rest))
		}
		if command == "versions" || command == "uninstall" {
			return usageErr(command, "it is for all platforms, without --profile and --api")
		}
		api, err := platform(inv, g.Options)
		if err != nil {
			return &cambium.Error{Command: name + " " + command, Err: err}
		}
		if fromAPI >= 0 {
			v, err := recommended(ctx, api)
			if err != nil {
				return &cambium.Error{Command: name + " " + command, Err: err}
			}
			rest = append(rest, v)
		}
		return hint(next(pin.With(ctx, api), with(inv, rest)), command, api)
	}
}

// hint tells how to install a missing version for this platform only.
func hint(err error, command, api string) error {
	var missing *versions.NotInstalled
	if !errors.As(err, &missing) {
		return err
	}
	return &cambium.Error{Command: strings.TrimSpace(name + " " + command), Err: missing,
		Hint: fmt.Sprintf("install it: %s update %s --api %s", name, missing.Version, api)}
}

func with(inv *cambium.Invocation, args []string) *cambium.Invocation {
	other := *inv
	other.Args = args
	return &other
}

// recommended asks a platform which CLI to use. No token is needed, or sent.
func recommended(ctx context.Context, api string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	p, err := (&cactus.Client{BaseURL: api}).Platform(ctx)
	var answer *cactus.APIError
	if errors.As(err, &answer) && answer.Status == 404 || err == nil && p.CLI.Recommended == "" {
		return "", fmt.Errorf("%s does not recommend a version", api)
	}
	if err != nil {
		return "", err
	}
	if !versions.Valid(p.CLI.Recommended) {
		return "", fmt.Errorf("%s recommends %q, which is not a version such as 1.2.0", api, p.CLI.Recommended)
	}
	return p.CLI.Recommended, nil
}
