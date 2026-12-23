package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"s42-dev-tools/internal/store"
	"s42-dev-tools/internal/tui"
)

const pickLimit = 500

// The methods below implement tui.Backend, so the terminal UI calls the same code as the commands.
var _ tui.Backend = (*App)(nil)

func (a *App) Status() (container, cluster bool) {
	return a.Broker.ContainerRunning(), a.Broker.ClusterReady()
}

func (a *App) PickItems(kind string) ([]tui.Item, error) {
	e, err := findEntity(kind)
	if err != nil {
		return nil, err
	}
	rows, err := e.list(a.Repo, pickLimit)
	if err != nil {
		return nil, err
	}
	items := make([]tui.Item, 0, len(rows))
	for _, r := range rows {
		items = append(items, tui.Item{ID: r[e.idCol], Desc: describe(r, e.descCols)})
	}
	return items, nil
}

func describe(r store.Row, cols []string) string {
	parts := make([]string, len(cols))
	for i, c := range cols {
		parts[i] = r[c]
	}
	return strings.Join(parts, "  ·  ")
}

// Payload returns the JSON the publish command would send, for review and editing.
func (a *App) Payload(kind, id, status string) (string, error) {
	_, payload, err := a.buildPayload(kind, id, status)
	if err != nil {
		return "", err
	}
	return encodePayload(payload)
}

// Publish sends an (edited) JSON payload of the given kind.
func (a *App) Publish(kind, payload string, out io.Writer) error {
	e, err := findEntity(kind)
	if err != nil {
		return err
	}
	decoded, err := decodePayload(payload)
	if err != nil {
		return err
	}
	return a.send(e, decoded, a.Cfg.AvroDir, out)
}

// Run executes a command line such as ["verify", "--company-id", "x"], writing its output to out.
func (a *App) Run(args []string, out io.Writer) error { return a.Execute(args, out) }

// CryptValue transforms one value without prompting inside the terminal UI.
func (a *App) CryptValue(action, value string, out io.Writer) error {
	if action != "encrypt" && action != "decrypt" {
		return fmt.Errorf("unknown crypt action %q", action)
	}
	key, err := a.endpointKeyForTUI("../horasphere-intelcom-web")
	if err != nil {
		return err
	}
	return cryptString(action, key, value, out, true)
}

// ViewCryptoKeys prints the same effective keys used by the TUI's crypto actions.
func (a *App) ViewCryptoKeys(out io.Writer) error {
	tomcat, config, err := endpointSecrets(false, a.loadCryptoKeys)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "TOMCAT_ENCRYPTION: %s\nHORASPHERE_CONFIG_KEY: %s\n", tomcat, config)
	return err
}

// CryptFile applies the workbook command without prompting inside the terminal UI.
func (a *App) CryptFile(action, path string, out io.Writer) error {
	var args []string
	if path != "" {
		if path == "~" || strings.HasPrefix(path, "~/") {
			home, err := os.UserHomeDir()
			if err != nil {
				return fmt.Errorf("resolve home directory: %w", err)
			}
			if path == "~" {
				path = home
			} else {
				path = filepath.Join(home, strings.TrimPrefix(path, "~/"))
			}
		}
		args = []string{"--input", path}
	}
	switch action {
	case "encrypt":
		return runEncrypt(args, out, a.endpointKeyForTUI)
	case "decrypt":
		return runDecrypt(args, out, a.endpointKeyForTUI)
	default:
		return fmt.Errorf("unknown crypt action %q", action)
	}
}
