package source_test

import (
	"context"
	"fmt"

	"github.com/cactus-platform/graft/source"
)

func ExampleGitHub() {
	// Releases with tags such as cli/v1.2.0, and archives such as
	// mytool_1.2.0_linux_amd64.tar.gz.
	src := source.GitHub{Repo: "me/monorepo", TagPrefix: "cli/v", Name: "mytool"}
	all, err := src.Versions(context.Background())
	fmt.Println(all, err)
}
