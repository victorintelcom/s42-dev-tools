package broker

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"pulsar-dev-tool/internal/config"
)

type fakeDocker struct {
	calls []string
	// reply returns stdout, stderr and error for a docker command line
	reply func(line string) (string, string, error)
}

func (f *fakeDocker) Run(_ string, args ...string) (string, string, error) {
	line := strings.Join(args, " ")
	f.calls = append(f.calls, line)
	if f.reply == nil {
		return "", "", nil
	}
	return f.reply(line)
}

func newBroker(t *testing.T, status int, d *fakeDocker) *Broker {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) }))
	t.Cleanup(srv.Close)
	cfg := config.Default()
	cfg.AdminURL = srv.URL
	b := New(cfg, d)
	b.PollInterval = time.Millisecond
	return b
}

func TestSetupToleratesExistingTopicsButFailsOnOtherErrors(t *testing.T) {
	d := &fakeDocker{reply: func(string) (string, string, error) {
		return "", "Topic already exists", errors.New("exit 1")
	}}
	if err := newBroker(t, 200, d).Setup(io.Discard); err != nil {
		t.Fatalf("already-exists must be ignored: %v", err)
	}

	d = &fakeDocker{reply: func(string) (string, string, error) { return "", "boom", errors.New("exit 1") }}
	if err := newBroker(t, 200, d).Setup(io.Discard); err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("expected the admin error, got %v", err)
	}
}

func TestSetupRequiresReadyCluster(t *testing.T) {
	if err := newBroker(t, 503, &fakeDocker{}).Setup(io.Discard); err == nil {
		t.Fatal("expected an error when the cluster is not ready")
	}
}

func TestUpStartsContainerOnlyWhenNotRunning(t *testing.T) {
	d := &fakeDocker{reply: func(line string) (string, string, error) {
		switch {
		case strings.HasPrefix(line, "inspect"):
			return "false\n", "", nil
		case strings.HasPrefix(line, "rm"):
			return "", "Error: No such container: horasphere-pulsar", errors.New("exit 1")
		}
		return "", "", nil
	}}
	if err := newBroker(t, 200, d).Up(io.Discard, time.Second); err != nil {
		t.Fatal(err)
	}
	var ran bool
	for _, c := range d.calls {
		ran = ran || strings.HasPrefix(c, "run -d --name horasphere-pulsar -p 6650:6650 -p ") && strings.Contains(c, ":8080 ")
	}
	if !ran {
		t.Fatalf("container was not started: %v", d.calls)
	}

	running := &fakeDocker{reply: func(string) (string, string, error) { return "true", "", nil }}
	if err := newBroker(t, 200, running).Up(io.Discard, time.Second); err != nil || len(running.calls) != 1 {
		t.Fatalf("running container must not be recreated: err=%v calls=%v", err, running.calls)
	}
}

func TestUpTimesOutWhenClusterNeverReady(t *testing.T) {
	d := &fakeDocker{reply: func(string) (string, string, error) { return "true", "", nil }}
	if err := newBroker(t, 503, d).Up(io.Discard, 20*time.Millisecond); err == nil {
		t.Fatal("expected a timeout error")
	}
}

func TestConfigSnippetUsesConfiguredValues(t *testing.T) {
	cfg := config.Default()
	cfg.BrokerURL = "pulsar://example:1234"
	snippet := New(cfg, &fakeDocker{}).ConfigSnippet()
	for _, want := range []string{`consumer: "pulsar://example:1234"`, `name: "persistent://public/default/companies"`,
		`vehicle-enrichment: "local-vehicle-enrichment-subscription"`} {
		if !strings.Contains(snippet, want) {
			t.Errorf("snippet is missing %q", want)
		}
	}
}
