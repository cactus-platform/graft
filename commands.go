package graft

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/cactus-platform/graft/cambium"
	"github.com/cactus-platform/graft/internal/pin"
	"github.com/cactus-platform/graft/internal/selfreplace"
	"github.com/cactus-platform/graft/internal/versions"
)

var partial = regexp.MustCompile(`\A[0-9]+(\.[0-9]+){0,2}\z`)

// command is one run of a command of the manager.
type command struct {
	name, usage string
	pos         []string
	flags       map[string]bool
}

func (m manager) usageErr(name, format string, args ...any) error {
	return &cambium.Error{Command: m.Name + " " + name, Code: 2, Hint: "see: " + m.Name + " " + name + " --help", Err: fmt.Errorf(format, args...)}
}

// parse reads the arguments. It returns nil when it answered with the help.
func (m manager) parse(inv *cambium.Invocation, name, usage, about string, least, most int, flags ...string) (*command, error) {
	c := &command{name: name, usage: m.Name + " " + name + usage, flags: map[string]bool{}}
	for _, a := range inv.Args {
		switch {
		case a == "--help" || a == "-h":
			_, err := fmt.Fprintf(inv.Out, "%s\n\nUsage:\n  %s\n", about, c.usage)
			return nil, err
		case slices.Contains(flags, a):
			c.flags[a] = true
		case strings.HasPrefix(a, "-"):
			return nil, m.usageErr(name, "unknown option %s", a)
		default:
			c.pos = append(c.pos, a)
		}
	}
	if len(c.pos) < least || len(c.pos) > most {
		return nil, m.usageErr(name, "usage: %s", c.usage)
	}
	return c, nil
}

// failed adds the command to an error that does not have one.
func (m manager) failed(name string, err error) error {
	var e *cambium.Error
	if err == nil {
		return nil
	}
	if errors.As(err, &e) {
		if e.Command != "" {
			return err
		}
		return &cambium.Error{Command: m.Name + " " + name, Hint: e.Hint, Code: e.Code, Err: err}
	}
	return &cambium.Error{Command: m.Name + " " + name, Err: err}
}

func (m manager) update(ctx context.Context, inv *cambium.Invocation) error {
	about := "Install the latest version of " + m.Name + ", or the given one, and use it from now on.\n1.2 is the newest version that begins with it."
	usage := " [version]"
	if m.Self != nil {
		about += " \"graft\" is this version manager itself."
		usage = " [version | graft]"
	}
	c, err := m.parse(inv, "update", usage, about, 0, 2)
	if c == nil {
		return err
	}
	if len(c.pos) > 0 && c.pos[0] == "graft" && m.Self != nil {
		if len(c.pos) > 1 || pin.From(ctx) != "" {
			return m.usageErr("update", "update graft always installs the latest, for everything")
		}
		return m.failed("update", m.updateSelf(ctx, inv))
	}
	if len(c.pos) > 1 {
		return m.usageErr("update", "usage: %s", c.usage)
	}
	want := ""
	if len(c.pos) > 0 {
		if want = c.pos[0]; !partial.MatchString(want) {
			return m.usageErr("update", "%q is not a version such as 1.2.0 or 1.2", want)
		}
	}
	return m.failed("update", m.install(ctx, inv, want))
}

func (m manager) install(ctx context.Context, inv *cambium.Invocation, want string) error {
	s, err := m.store(inv)
	if err != nil {
		return err
	}
	v := want
	if !versions.Valid(v) {
		all, err := m.Source.Versions(ctx)
		if err != nil {
			return err
		}
		if v = versions.Match(want, all); v == "" {
			if want == "" {
				return fmt.Errorf("%s has no released version", m.Name)
			}
			return fmt.Errorf("no version %s of %s was released", want, m.Name)
		}
	}
	if s.Has(v) {
		fmt.Fprintf(inv.Out, "%s %s is already installed\n", m.Name, v)
	} else {
		fmt.Fprintf(inv.Err, "downloading %s %s...\n", m.Name, v)
		if err := s.Install(ctx, v, m.Source.Fetch); err != nil {
			return err
		}
		fmt.Fprintf(inv.Out, "%s %s installed\n", m.Name, v)
	}
	return m.choose(ctx, inv, v)
}

// choose makes v the default, or the version of a pin.
func (m manager) choose(ctx context.Context, inv *cambium.Invocation, v string) error {
	c, path, err := m.choices(inv)
	if err != nil {
		return err
	}
	name := pin.From(ctx)
	if name == "" {
		c.Default = v
	} else {
		c.Pins[name] = v
	}
	if err := c.Save(path); err != nil {
		return err
	}
	if name != "" {
		fmt.Fprintf(inv.Out, "using %s for %s\n", v, name)
		return nil
	}
	fmt.Fprintf(inv.Out, "using %s by default\n", v)
	if first, err := m.before(ctx, inv); err == nil && first != "" && first != v {
		fmt.Fprintf(inv.Err, "note: that has no effect here, where %s still comes first (see: %s versions)\n", first, m.Name)
	}
	return nil
}

func (m manager) use(ctx context.Context, inv *cambium.Invocation) error {
	c, err := m.parse(inv, "use", " <version>", "Use an installed version of "+m.Name+" from now on.", 1, 1)
	if c == nil {
		return err
	}
	return m.failed("use", m.useVersion(ctx, inv, c.pos[0]))
}

func (m manager) useVersion(ctx context.Context, inv *cambium.Invocation, want string) error {
	if name := pin.From(ctx); want == "default" && name != "" {
		c, path, err := m.choices(inv)
		if err != nil {
			return err
		}
		delete(c.Pins, name)
		if err := c.Save(path); err != nil {
			return err
		}
		fmt.Fprintf(inv.Out, "using the default for %s\n", name)
		return nil
	}
	if !partial.MatchString(want) {
		return m.usageErr("use", "%q is not a version such as 1.2.0 or 1.2", want)
	}
	s, err := m.store(inv)
	if err != nil {
		return err
	}
	all, err := s.List()
	if err != nil {
		return err
	}
	v := versions.Match(want, all)
	if v == "" {
		return m.missing(want)
	}
	return m.choose(ctx, inv, v)
}

// line is a line of versions.
type line struct {
	Version   string   `json:"version"`
	Installed bool     `json:"installed"`
	Used      bool     `json:"used"` // by a command run here and now
	Default   bool     `json:"default"`
	Pins      []string `json:"pins"`
}

func (m manager) versions(ctx context.Context, inv *cambium.Invocation) error {
	c, err := m.parse(inv, "versions", " [--remote] [--json]", "List the installed versions of "+m.Name+", and what uses them. * is the one used here.\n--remote lists all released versions.", 0, 0, "--remote", "--json")
	if c == nil {
		return err
	}
	return m.failed("versions", m.list(ctx, inv, c.flags["--remote"], c.flags["--json"]))
}

func (m manager) list(ctx context.Context, inv *cambium.Invocation, remote, asJSON bool) error {
	s, err := m.store(inv)
	if err != nil {
		return err
	}
	c, _, err := m.choices(inv)
	if err != nil {
		return err
	}
	used, err := m.before(ctx, inv)
	if err != nil {
		return err
	}
	if used == "" {
		used = c.Default
	}
	all, err := s.List()
	if err != nil {
		return err
	}
	if remote {
		released, err := m.Source.Versions(ctx)
		if err != nil {
			return err
		}
		all = append(all, released...)
	}
	// what is chosen but missing would explain an error
	for _, v := range append(slices.Collect(maps.Values(c.Pins)), c.Default) {
		if versions.Valid(v) {
			all = append(all, v)
		}
	}
	slices.SortFunc(all, func(a, b string) int { return versions.Compare(b, a) })
	all = slices.Compact(all)
	lines := []line{}
	for _, v := range all {
		lines = append(lines, line{v, s.Has(v), v == used, v == c.Default, pinned(c.Pins, v)})
	}
	if asJSON {
		e := json.NewEncoder(inv.Out)
		e.SetIndent("", "  ")
		return e.Encode(lines)
	}
	width := 0
	for _, l := range lines {
		width = max(width, len(l.Version))
	}
	for _, l := range lines {
		mark := " "
		if l.Used {
			mark = "*"
		}
		var notes []string
		if remote && l.Installed {
			notes = append(notes, "installed")
		}
		if !l.Installed && (l.Default || len(l.Pins) > 0) {
			notes = append(notes, "not installed")
		}
		if l.Default {
			notes = append(notes, "default")
		}
		notes = append(notes, l.Pins...)
		text := fmt.Sprintf("%s %-*s  %s", mark, width, l.Version, strings.Join(notes, ", "))
		if _, err := fmt.Fprintln(inv.Out, strings.TrimRight(text, " ")); err != nil {
			return err
		}
	}
	return nil
}

// pinned lists the pins of a version.
func pinned(pins map[string]string, v string) []string {
	names := []string{}
	for _, name := range slices.Sorted(maps.Keys(pins)) {
		if pins[name] == v {
			names = append(names, name)
		}
	}
	return names
}

func (m manager) uninstall(_ context.Context, inv *cambium.Invocation) error {
	c, err := m.parse(inv, "uninstall", " <version>", "Remove an installed version of "+m.Name+".", 1, 1)
	if c == nil {
		return err
	}
	if !versions.Valid(c.pos[0]) {
		return m.usageErr("uninstall", "%q is not a full version such as 1.2.0", c.pos[0])
	}
	return m.failed("uninstall", m.remove(inv, c.pos[0]))
}

func (m manager) remove(inv *cambium.Invocation, v string) error {
	s, err := m.store(inv)
	if err != nil {
		return err
	}
	c, _, err := m.choices(inv)
	if err != nil {
		return err
	}
	if !s.Has(v) {
		return &versions.NotInstalled{Tool: m.Name, Version: v}
	}
	users := pinned(c.Pins, v)
	if c.Default == v {
		users = append([]string{"the default"}, users...)
	}
	if len(users) > 0 {
		return fmt.Errorf("%s %s is in use: %s", m.Name, v, strings.Join(users, ", "))
	}
	if err := s.Remove(v); err != nil {
		return err
	}
	fmt.Fprintf(inv.Out, "%s %s uninstalled\n", m.Name, v)
	return nil
}

func (m manager) updateSelf(ctx context.Context, inv *cambium.Invocation) error {
	all, err := m.Self.Versions(ctx)
	if err != nil {
		return err
	}
	v := versions.Match("", all)
	if v == "" {
		return errors.New("graft has no released version")
	}
	if versions.Valid(m.Version) && versions.Compare(v, m.Version) <= 0 {
		fmt.Fprintf(inv.Out, "graft %s is the latest\n", m.Version)
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "graft-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	fmt.Fprintf(inv.Err, "downloading graft %s...\n", v)
	if err := m.Self.Fetch(ctx, v, tmp); err != nil {
		return err
	}
	if err := selfreplace.Replace(exe, filepath.Join(tmp, m.program())); err != nil {
		return fmt.Errorf("cannot replace %s, nothing was changed: %w", exe, err)
	}
	fmt.Fprintf(inv.Out, "graft %s installed\n", v)
	return nil
}
