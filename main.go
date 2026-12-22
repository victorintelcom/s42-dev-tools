// pulsar-dev-tool manages a local Pulsar standalone broker and publishes Avro test messages
// for the Horasphere Salesforce synchronization flows.
package main

import (
	"errors"
	"fmt"
	"os"

	"pulsar-dev-tool/internal/cli"
	"pulsar-dev-tool/internal/config"
	"pulsar-dev-tool/internal/docker"
	"pulsar-dev-tool/internal/publish"
)

func main() { os.Exit(run(os.Args[1:])) }

func run(args []string) int {
	if len(args) == 0 {
		if !isTerminal(os.Stdin) {
			fmt.Println(cli.Usage())
			return 2
		}
		args = []string{"tui"}
	}
	if args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		fmt.Println(cli.Usage())
		return 0
	}

	cfg := config.FromEnv(os.Getenv)
	pub := &publish.Pulsar{URL: cfg.BrokerURL}
	defer pub.Close()

	err := cli.New(cfg, docker.CLI{}, pub).Execute(args, os.Stdout)
	switch {
	case errors.Is(err, cli.ErrUnknownCommand):
		fmt.Println(cli.Usage())
		return 2
	case err != nil:
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	return 0
}

func isTerminal(f *os.File) bool {
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}
