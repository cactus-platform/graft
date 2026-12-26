// Package choices keeps which version to run: the default, and the pins.
package choices

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/cactus-platform/graft/internal/atomicfile"
)

// Choices is the content of the file.
type Choices struct {
	Default string            `json:"default,omitempty"`
	Pins    map[string]string `json:"pins,omitempty"` // versions, by what they are for
}

// Path is where the file of a tool is: beside its configuration.
func Path(tool string, getenv func(string) string) (string, error) {
	dir := getenv("XDG_CONFIG_HOME")
	if !filepath.IsAbs(dir) { // relative paths are to be ignored, says the XDG specification
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, tool, "graft.json"), nil
}

// Load reads the file. A missing one is empty Choices.
func Load(path string) (*Choices, error) {
	c := &Choices{}
	b, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if err == nil {
		if err := json.Unmarshal(b, c); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
	}
	if c.Pins == nil {
		c.Pins = map[string]string{}
	}
	return c, nil
}

// Save replaces the file.
func (c *Choices) Save(path string) error {
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return atomicfile.Write(path, bytes.NewReader(append(b, '\n')), 0o600)
}
