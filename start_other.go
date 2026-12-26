//go:build !unix

package graft

import (
	"errors"

	"github.com/cactus-platform/graft/cambium"
)

func replace(string, *cambium.Invocation) error { return errors.ErrUnsupported }
