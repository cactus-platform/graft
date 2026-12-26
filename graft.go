// Package graft is a version manager for a command-line program. It is installed
// under the name of the program, answers the commands update, use, versions and
// uninstall, and runs everything else with the right version of the program.
//
//	func main() {
//		cambium.Main(graft.New(graft.Config{
//			Name:   "mytool",
//			Source: source.GitHub{Repo: "me/mytool", TagPrefix: "v"},
//		}))
//	}
package graft

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/cactus-platform/graft/cambium"
	"github.com/cactus-platform/graft/internal/choices"
	"github.com/cactus-platform/graft/internal/versions"
	"github.com/cactus-platform/graft/source"
)

// Config describes the program to manage.
type Config struct {
	Name   string        // of the program, as users type it
	Source source.Source // of its versions

	// Choose is asked for the version to run, before the default. An empty
	// answer leaves it to the default. The commands of the manager ask it too,
	// to tell what is used: then Args are those after the name of the command.
	// It is optional.
	Choose func(context.Context, *cambium.Invocation) (string, error)
	// Middleware runs around everything, also what is passed on to the program.
	// The first one is the outermost. An Errors is already around it.
	Middleware []cambium.Middleware

	// Self has the versions of the manager itself, for "update graft". Version
	// is the one that runs; the program sees it in $<NAME>_GRAFT. In an archive
	// of Self, the manager is named Name too. Optional.
	Self    source.Source
	Version string
}

type manager struct{ Config }

// New returns the version manager. It panics without a Name or a Source.
func New(cfg Config) cambium.Handler {
	if cfg.Name == "" || cfg.Source == nil {
		panic("graft: Config needs a Name and a Source")
	}
	m := manager{cfg}
	around := []cambium.Middleware{cambium.Errors(cfg.Name)}
	around = append(around, cfg.Middleware...)
	around = append(around, cambium.Commands(map[string]cambium.Handler{
		"update":    m.update,
		"upgrade":   m.update,
		"use":       m.use,
		"versions":  m.versions,
		"uninstall": m.uninstall,
	}))
	return cambium.Chain(m.run, around...)
}

// variable is the name of an environment variable of the program.
func (m manager) variable(suffix string) string {
	return strings.ToUpper(strings.ReplaceAll(m.Name, "-", "_")) + suffix
}

// program is the file name of the program.
func (m manager) program() string {
	if runtime.GOOS == "windows" {
		return m.Name + ".exe"
	}
	return m.Name
}

func (m manager) store(inv *cambium.Invocation) (versions.Store, error) {
	dir := inv.Getenv("XDG_DATA_HOME")
	if !filepath.IsAbs(dir) {
		dir = ""
		if runtime.GOOS == "windows" {
			dir = inv.Getenv("LOCALAPPDATA")
		}
	}
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return versions.Store{}, err
		}
		dir = filepath.Join(home, ".local", "share")
	}
	return versions.Store{Dir: filepath.Join(dir, m.Name, "versions"), Program: m.program()}, nil
}

func (m manager) choices(inv *cambium.Invocation) (*choices.Choices, string, error) {
	path, err := choices.Path(m.Name, inv.Getenv)
	if err != nil {
		return nil, "", err
	}
	c, err := choices.Load(path)
	return c, path, err
}

// before finds a version that comes before the default, if there is one.
func (m manager) before(ctx context.Context, inv *cambium.Invocation) (string, error) {
	name := m.variable("_VERSION")
	v, from := inv.Getenv(name), "$"+name
	if v == "" && m.Choose != nil {
		var err error
		if v, err = m.Choose(ctx, inv); err != nil {
			return "", err
		}
		from = "the chosen version"
	}
	if v != "" && !versions.Valid(v) {
		return "", fmt.Errorf("%s is %q, not a version such as 1.2.0", from, v)
	}
	return v, nil
}

// run hands the command to the right version of the program.
func (m manager) run(ctx context.Context, inv *cambium.Invocation) error {
	s, err := m.store(inv)
	if err != nil {
		return err
	}
	v, err := m.before(ctx, inv)
	if err != nil {
		return err
	}
	if v == "" {
		c, path, err := m.choices(inv)
		if err != nil {
			return err
		}
		if v = c.Default; v == "" {
			return &cambium.Error{Err: fmt.Errorf("no version of %s is installed", m.Name), Hint: "install the latest: " + m.Name + " update"}
		}
		if !versions.Valid(v) {
			return fmt.Errorf("%s: the default is %q, not a version such as 1.2.0", path, v)
		}
	}
	if !s.Has(v) {
		return m.missing(v)
	}
	return start(filepath.Join(s.Path(v), s.Program), &cambium.Invocation{
		Args: inv.Args, Env: append(inv.Env[:len(inv.Env):len(inv.Env)], m.variable("_GRAFT")+"="+m.Version),
		In: inv.In, Out: inv.Out, Err: inv.Err,
	})
}

func (m manager) missing(v string) error {
	return &cambium.Error{Err: &versions.NotInstalled{Tool: m.Name, Version: v}, Hint: fmt.Sprintf("install it, as the default: %s update %s", m.Name, v)}
}
