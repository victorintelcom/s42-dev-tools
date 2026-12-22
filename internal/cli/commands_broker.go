package cli

import (
	"flag"
	"fmt"
	"io"
	"time"

	"pulsar-dev-tool/internal/tui"
)

func cmdTUI(a *App, _ []string, _ io.Writer) error { return tui.Run(a) }

func cmdUp(a *App, args []string, out io.Writer) error {
	fs := flag.NewFlagSet("up", flag.ContinueOnError)
	timeout := fs.Duration("timeout", 3*time.Minute, "max time to wait for the broker")
	if done, err := parseFlags(fs, args, out); done {
		return err
	}
	return a.Broker.Up(out, *timeout)
}

func cmdDown(a *App, _ []string, out io.Writer) error { return a.Broker.Down(out) }

func cmdStatus(a *App, _ []string, out io.Writer) error {
	a.Broker.Status(out)
	return nil
}

func cmdSetup(a *App, _ []string, out io.Writer) error { return a.Broker.Setup(out) }

func cmdConfig(a *App, _ []string, out io.Writer) error {
	_, err := fmt.Fprint(out, a.Broker.ConfigSnippet())
	return err
}
