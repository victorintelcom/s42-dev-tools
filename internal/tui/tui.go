// Package tui is the interactive terminal UI; it talks to the rest of the tool only through Backend.
package tui

import (
	"io"

	tea "github.com/charmbracelet/bubbletea"
)

// Item is one selectable id with a short description.
type Item struct{ ID, Desc string }

// StatusChecker reports the broker state.
type StatusChecker interface {
	Status() (container, cluster bool)
}

// Picker lists the selectable ids of a kind: "company", "driver" or "vehicle".
type Picker interface {
	PickItems(kind string) ([]Item, error)
}

// Publisher builds and sends payloads.
type Publisher interface {
	// Payload returns the JSON that would be published for the id, for review and editing.
	Payload(kind, id, status string) (string, error)
	Publish(kind, payload string, out io.Writer) error
}

// CommandRunner executes a command line such as ["verify", "--company-id", "x"], writing its output to out.
type CommandRunner interface {
	Run(args []string, out io.Writer) error
}

// Crypto handles endpoint strings and workbooks without terminal prompts.
type Crypto interface {
	CryptValue(action, value string, out io.Writer) error
	CryptFile(action, path string, out io.Writer) error
	SaveCryptoKeys(tomcat, config string) error
	ViewCryptoKeys(out io.Writer) error
}

type CredentialTester interface {
	TestCredentials(env string, out io.Writer) error
}

// Backend is everything the UI needs from the application.
type Backend interface {
	StatusChecker
	Picker
	Publisher
	CommandRunner
	Crypto
	CredentialTester
}

// Run opens the terminal UI and blocks until it exits.
func Run(b Backend) error {
	_, err := tea.NewProgram(newModel(b), tea.WithAltScreen()).Run()
	return err
}
