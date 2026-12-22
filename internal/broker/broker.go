// Package broker manages the local Pulsar standalone container.
package broker

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"pulsar-dev-tool/internal/config"
	"pulsar-dev-tool/internal/docker"
)

// Broker starts, stops and configures the Pulsar container described by Cfg.
type Broker struct {
	Cfg    config.Config
	Docker docker.Runner
	HTTP   *http.Client
	// PollInterval is the delay between readiness checks in Up.
	PollInterval time.Duration
}

func New(cfg config.Config, d docker.Runner) *Broker {
	return &Broker{Cfg: cfg, Docker: d, HTTP: &http.Client{Timeout: 3 * time.Second}, PollInterval: 2 * time.Second}
}

func SubscriptionFor(key string) string { return "local-" + key + "-subscription" }

func (b *Broker) ContainerRunning() bool {
	out, _, err := b.Docker.Run("", "inspect", "-f", "{{.State.Running}}", b.Cfg.ContainerName)
	return err == nil && strings.TrimSpace(out) == "true"
}

func (b *Broker) ClusterReady() bool {
	resp, err := b.HTTP.Get(b.Cfg.AdminURL + "/admin/v2/clusters")
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

func (b *Broker) Up(w io.Writer, timeout time.Duration) error {
	if !b.ContainerRunning() {
		// remove a stopped container of the same name; a missing one is fine
		if _, stderr, err := b.Docker.Run("", "rm", "-f", b.Cfg.ContainerName); err != nil &&
			!strings.Contains(stderr, "No such container") {
			return fmt.Errorf("docker rm: %s", strings.TrimSpace(stderr))
		}
		if _, stderr, err := b.Docker.Run("", "run", "-d", "--name", b.Cfg.ContainerName,
			"-p", b.Cfg.BrokerPort()+":6650", "-p", b.Cfg.AdminPort()+":8080",
			b.Cfg.Image, "bin/pulsar", "standalone"); err != nil {
			return fmt.Errorf("docker run: %s", strings.TrimSpace(stderr))
		}
	}
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if b.ClusterReady() {
			fmt.Fprintln(w, "Pulsar ready at", b.Cfg.BrokerURL, "(admin", b.Cfg.AdminURL+")")
			return nil
		}
		time.Sleep(b.PollInterval)
	}
	return fmt.Errorf("broker not ready after %s", timeout)
}

func (b *Broker) Down(w io.Writer) error {
	if _, stderr, err := b.Docker.Run("", "rm", "-f", b.Cfg.ContainerName); err != nil {
		return fmt.Errorf("docker rm: %s", strings.TrimSpace(stderr))
	}
	fmt.Fprintln(w, "removed", b.Cfg.ContainerName)
	return nil
}

func (b *Broker) Status(w io.Writer) {
	fmt.Fprintln(w, "container running:", b.ContainerRunning())
	fmt.Fprintln(w, "cluster ready:    ", b.ClusterReady())
}

// admin runs pulsar-admin in the container and returns stdout and stderr combined.
func (b *Broker) admin(args ...string) (string, error) {
	stdout, stderr, err := b.Docker.Run("", append([]string{"exec", b.Cfg.ContainerName, "bin/pulsar-admin"}, args...)...)
	return strings.TrimSpace(stdout + "\n" + stderr), err
}

func (b *Broker) Setup(w io.Writer) error {
	if !b.ClusterReady() {
		return fmt.Errorf("broker not ready; run 'pulsar-dev-tool up' first")
	}
	for _, key := range b.Cfg.TopicKeys {
		topic := b.Cfg.TopicPrefix + key
		if out, err := b.admin("topics", "create", topic); err != nil && !strings.Contains(out, "already exists") {
			return fmt.Errorf("create topic %s: %s", topic, out)
		}
		// the subscription must exist before publishing, otherwise early messages are dropped
		if out, err := b.admin("topics", "create-subscription", "-s", SubscriptionFor(key), topic); err != nil &&
			!strings.Contains(out, "already exists") {
			return fmt.Errorf("create subscription for %s: %s", topic, out)
		}
		fmt.Fprintf(w, "ready: %s (%s)\n", topic, SubscriptionFor(key))
	}
	return nil
}

// ConfigSnippet returns the pulsar: yml snippet for application-dev.yml.
func (b *Broker) ConfigSnippet() string {
	var s strings.Builder
	s.WriteString("pulsar:\n")
	s.WriteString("  service-url:\n    consumer: \"" + b.Cfg.BrokerURL + "\"\n    producer: \"" + b.Cfg.BrokerURL + "\"\n")
	s.WriteString("  apikey:\n    consumer: \"local-dummy-token\"\n    producer: \"local-dummy-token\"\n")
	s.WriteString("  acknowledge:\n    global: true\n")
	for _, key := range b.Cfg.TopicKeys {
		s.WriteString("    " + key + ": true\n")
	}
	s.WriteString("  listener-start-delay-in-min: 0\n  topics:\n")
	for _, key := range b.Cfg.TopicKeys {
		s.WriteString("    " + key + ":\n      name: \"" + b.Cfg.TopicPrefix + key + "\"\n")
	}
	s.WriteString("  subscriptions:\n")
	for _, key := range b.Cfg.TopicKeys {
		s.WriteString("    " + key + ": \"" + SubscriptionFor(key) + "\"\n")
	}
	return s.String()
}
