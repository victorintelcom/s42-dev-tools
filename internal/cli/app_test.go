package cli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pulsar-dev-tool/internal/config"
	"pulsar-dev-tool/internal/store"
)

type fakeStore struct{ rows map[string][]store.Row }

// Query returns the rows registered for the first key contained in the SQL.
func (f fakeStore) Query(sql string) ([]store.Row, error) {
	for k, rows := range f.rows {
		if strings.Contains(sql, k) {
			return rows, nil
		}
	}
	return nil, nil
}

type published struct {
	topic, schema string
	payload       map[string]any
}

type fakePublisher struct {
	sent []published
	err  error
}

func (f *fakePublisher) Publish(_ context.Context, topic, schema string, payload map[string]any) (string, error) {
	f.sent = append(f.sent, published{topic, schema, payload})
	return "1:2", f.err
}
func (f *fakePublisher) Close() {}

func newApp(t *testing.T, rows map[string][]store.Row) (*App, *fakePublisher) {
	t.Helper()
	dir := t.TempDir()
	for _, f := range []string{"CompaniesGlobal.avsc", "DriversGlobal.avsc", "Vehicle.avsc"} {
		if err := os.WriteFile(filepath.Join(dir, f), []byte("schema:"+f), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cfg := config.Default()
	cfg.AvroDir = dir
	pub := &fakePublisher{}
	return &App{Cfg: cfg, Repo: store.Repository{Store: fakeStore{rows}}, Pub: pub}, pub
}

func TestEveryCommandIsListedInUsageAndDispatchable(t *testing.T) {
	usage := Usage()
	seen := map[string]bool{}
	for _, c := range Commands() {
		if seen[c.Name] || c.Run == nil || c.Desc == "" {
			t.Errorf("invalid or duplicate command %q", c.Name)
		}
		seen[c.Name] = true
		if !strings.Contains(usage, c.Name) {
			t.Errorf("usage does not mention %q", c.Name)
		}
	}
	if err := (&App{}).Execute([]string{"bogus"}, &bytes.Buffer{}); !errors.Is(err, ErrUnknownCommand) {
		t.Fatalf("got %v", err)
	}
}

func TestPublishVehicleSendsToTheEntityTopicWithItsSchema(t *testing.T) {
	app, pub := newApp(t, map[string][]store.Row{
		"FROM vehicle WHERE": {{"vehicle_id": "V1", "vin": "X", "license_plate": "P", "status_code": "Active", "company_id": "C1"}},
	})
	var out bytes.Buffer
	if err := app.Execute([]string{"publish-vehicle", "--vehicle-id", "V1", "--status", "Inactive"}, &out); err != nil {
		t.Fatal(err)
	}
	if len(pub.sent) != 1 {
		t.Fatalf("sent %d messages", len(pub.sent))
	}
	got := pub.sent[0]
	if got.topic != "persistent://public/default/vehicles" || got.schema != "schema:Vehicle.avsc" || got.payload["status_code"] != "Inactive" {
		t.Fatalf("unexpected message: %+v", got)
	}
	if !strings.Contains(out.String(), "published to vehicles") {
		t.Fatalf("output: %q", out.String())
	}
}

func TestDryRunPrintsPayloadWithoutPublishing(t *testing.T) {
	app, pub := newApp(t, map[string][]store.Row{"FROM vehicle WHERE": {{"vehicle_id": "V1"}}})
	var out bytes.Buffer
	if err := app.Execute([]string{"publish-vehicle", "--vehicle-id", "V1", "--dry-run"}, &out); err != nil {
		t.Fatal(err)
	}
	if len(pub.sent) != 0 || !strings.Contains(out.String(), `"vehicle_id": "V1"`) {
		t.Fatalf("sent=%d out=%q", len(pub.sent), out.String())
	}
}

func TestPublishRequiresIDUnlessPayloadFile(t *testing.T) {
	app, _ := newApp(t, nil)
	if err := app.Execute([]string{"publish-driver"}, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "--driver-id") {
		t.Fatalf("got %v", err)
	}
	file := filepath.Join(t.TempDir(), "p.json")
	if err := os.WriteFile(file, []byte(`{"driver_id":"D1"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := app.Execute([]string{"publish-driver", "--payload-file", file}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
}

func TestPublishFailureIsReported(t *testing.T) {
	app, pub := newApp(t, map[string][]store.Row{"FROM vehicle WHERE": {{"vehicle_id": "V1"}}})
	pub.err = errors.New("broker down")
	err := app.Execute([]string{"publish-vehicle", "--vehicle-id", "V1"}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "broker down") {
		t.Fatalf("got %v", err)
	}
}

func TestScenarioPublishesInactiveCompanyThenActiveDriver(t *testing.T) {
	app, pub := newApp(t, map[string][]store.Row{
		"FROM salesforce_company WHERE":          {{"company_id": "C1", "name": "Acme", "status": "Active"}},
		"UNION SELECT driver_id":                 {{"driver_id": "D1"}},
		"FROM salesforce_driver WHERE driver_id": {{"driver_id": "D1", "status": "Inactive"}},
	})
	if err := app.Execute([]string{"scenario", "--company-id", "C1"}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if len(pub.sent) != 2 || pub.sent[0].payload["status"] != "Inactive" || pub.sent[1].payload["status"] != "Active" ||
		!strings.HasSuffix(pub.sent[1].topic, "/drivers") {
		t.Fatalf("unexpected messages: %+v", pub.sent)
	}
}

func TestBackendPayloadRoundTripsThroughPublish(t *testing.T) {
	app, pub := newApp(t, map[string][]store.Row{"FROM vehicle WHERE": {{"vehicle_id": "V1"}}})
	text, err := app.Payload("vehicle", "V1", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := app.Publish("vehicle", text, &bytes.Buffer{}); err != nil || len(pub.sent) != 1 {
		t.Fatalf("err=%v sent=%d", err, len(pub.sent))
	}
	if err := app.Publish("vehicle", "{not json", &bytes.Buffer{}); err == nil {
		t.Fatal("invalid JSON must be rejected")
	}
	if _, err := app.Payload("nope", "x", ""); err == nil {
		t.Fatal("unknown kind must be rejected")
	}
}

func TestVerifyFlagHandling(t *testing.T) {
	app, _ := newApp(t, nil)
	if err := app.Execute([]string{"verify"}, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "--company-id") {
		t.Fatalf("got %v", err)
	}
	var out bytes.Buffer
	if err := app.Execute([]string{"verify", "-h"}, &out); err != nil || !strings.Contains(out.String(), "company-id") {
		t.Fatalf("-h must print the flags without failing: err=%v out=%q", err, out.String())
	}
}
