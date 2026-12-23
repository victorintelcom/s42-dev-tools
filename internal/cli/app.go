// Package cli implements the s42-dev-tools commands on top of injected collaborators.
package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"s42-dev-tools/internal/broker"
	"s42-dev-tools/internal/config"
	"s42-dev-tools/internal/docker"
	"s42-dev-tools/internal/publish"
	"s42-dev-tools/internal/store"
)

// App holds the collaborators every command works with.
type App struct {
	Cfg    config.Config
	Broker *broker.Broker
	Repo   DataSource
	Pub    publish.Publisher
	Docker docker.Runner
}

func New(cfg config.Config, d docker.Runner, pub publish.Publisher) *App {
	return &App{
		Cfg:    cfg,
		Broker: broker.New(cfg, d),
		Repo:   store.Repository{Store: store.MySQL{Docker: d, Container: cfg.DBContainer, Database: cfg.DBName}},
		Pub:    pub,
		Docker: d,
	}
}

// Command is one entry of the command registry; it drives both dispatch and the usage text.
type Command struct {
	Name, Desc string
	Run        func(a *App, args []string, out io.Writer) error
}

// ErrUnknownCommand is returned by Execute for a command that is not registered.
var ErrUnknownCommand = errors.New("unknown command")

// Commands returns the registry in the order shown by Usage.
func Commands() []Command {
	cmds := []Command{
		{"tui", "Open the interactive terminal UI (default when run without arguments in a terminal)", cmdTUI},
		{"up", "Start the Pulsar standalone container and wait until it is ready", cmdUp},
		{"down", "Remove the container", cmdDown},
		{"status", "Show the container and cluster status", cmdStatus},
		{"setup", "Create topics and subscriptions used by Horasphere", cmdSetup},
		{"config", "Print the pulsar: yml snippet for application-dev.yml", cmdConfig},
		{"decrypt", "Decrypt password values in a Horasphere Excel workbook", cmdDecrypt},
		{"encrypt", "Encrypt passwords in an Excel workbook for Horasphere", cmdEncrypt},
		{"crypt-string", "Encrypt or decrypt one Horasphere string", cmdCryptString},
		{"test-credentials", "Check endpoint credentials for a selected environment", cmdTestCredentials},
		{"list", "List ids found in the local database (optional: companies, drivers or vehicles)", cmdList},
	}
	for _, e := range entities() {
		cmds = append(cmds, e.publishCommand())
	}
	return append(cmds,
		Command{"scenario", "Publish an Inactive company, then an Active driver of that company", cmdScenario},
		Command{"verify", "Print the resulting broker/vehicle/issue/event state for a company", cmdVerify},
	)
}

// Usage renders the help text from the registry.
func Usage() string {
	var b strings.Builder
	b.WriteString("s42-dev-tools <command> [flags]\n\nCommands:\n")
	for _, c := range Commands() {
		fmt.Fprintf(&b, "  %-17s %s\n", c.Name, c.Desc)
	}
	b.WriteString(`
The tool only reads the database; it never writes to it.

Environment overrides: PULSAR_DEV_CONTAINER, PULSAR_DEV_IMAGE, PULSAR_DEV_BROKER_URL, PULSAR_DEV_ADMIN_URL,
PULSAR_DEV_TOPIC_PREFIX, PULSAR_DEV_DB_CONTAINER, PULSAR_DEV_DB_NAME, PULSAR_DEV_AVRO_DIR.

Run 's42-dev-tools <command> -h' for command flags.`)
	return b.String()
}

// Execute runs the command named by args[0] with the remaining args, writing its output to out.
func (a *App) Execute(args []string, out io.Writer) error {
	if len(args) == 0 {
		return ErrUnknownCommand
	}
	for _, c := range Commands() {
		if c.Name == args[0] {
			return c.Run(a, args[1:], out)
		}
	}
	return fmt.Errorf("%w: %s", ErrUnknownCommand, args[0])
}

// parseFlags parses args into fs, reporting done=true when -h was handled.
func parseFlags(fs *flag.FlagSet, args []string, out io.Writer) (done bool, err error) {
	fs.SetOutput(out)
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return true, nil
		}
		return true, err
	}
	return false, nil
}
