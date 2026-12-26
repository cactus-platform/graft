package graft_test

import (
	"github.com/cactus-platform/graft"
	"github.com/cactus-platform/graft/cambium"
	"github.com/cactus-platform/graft/source"
)

func Example() {
	cambium.Main(graft.New(graft.Config{
		Name:   "mytool",
		Source: source.GitHub{Repo: "me/mytool", TagPrefix: "v"},
	}))
}
