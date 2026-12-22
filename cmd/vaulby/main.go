// Command vaulby backs up 1Password vaults to JSON and CSV on this Mac.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/aerixity-labs/vaulby/internal/cli"
)

// version is set at build time: -ldflags "-X main.version=1.2.3".
var version = "dev"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)

	code := cli.New(version).Execute(ctx, os.Args[1:])

	stop()
	os.Exit(code)
}
