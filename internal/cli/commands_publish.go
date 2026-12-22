package cli

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"pulsar-dev-tool/internal/jsonfmt"
	"pulsar-dev-tool/internal/publish"
	"pulsar-dev-tool/internal/store"
)

const publishTimeout = 30 * time.Second

// DataSource is the read-only database access the commands need; store.Repository implements it.
type DataSource interface {
	Companies(limit int) ([]store.Row, error)
	SalesforceDrivers(limit int) ([]store.Row, error)
	MappedDrivers(limit int) ([]store.Row, error)
	Vehicles(limit int) ([]store.Row, error)
	LoadCompany(id string) (company, manager store.Row, err error)
	LoadDriver(id string) (store.Row, error)
	LoadVehicle(id string) (store.Row, error)
	DriverIDForCompany(companyID string) (string, error)
	Verify(companyID string) ([]store.Section, error)
}

var _ DataSource = store.Repository{}

// listSection is one table of the list command; its rows also feed the TUI pickers.
type listSection struct {
	title string
	cols  []string
	query func(DataSource, int) ([]store.Row, error)
}

// entity describes a publishable kind of message; adding a kind means adding one entry here.
type entity struct {
	kind, topicKey, avroFile string
	idFlag, idHelp, desc     string
	statusHelp               string
	idCol                    string
	descCols                 []string
	sections                 []listSection
	build                    func(r DataSource, id, status string) (map[string]any, error)
}

// list returns the rows of every section of the entity.
func (e entity) list(r DataSource, limit int) ([]store.Row, error) {
	var all []store.Row
	for _, s := range e.sections {
		rows, err := s.query(r, limit)
		if err != nil {
			return nil, err
		}
		all = append(all, rows...)
	}
	return all, nil
}

var driverCols = []string{"driver_id", "driver_no", "company_name", "company_id", "status"}

func entities() []entity {
	return []entity{
		{
			kind: "company", topicKey: "companies", avroFile: "CompaniesGlobal.avsc",
			idFlag: "company-id", idHelp: "Salesforce company id from the database",
			desc: "Publish a company message built from the database row", statusHelp: "override the status, e.g. Inactive",
			idCol: "company_id", descCols: []string{"name", "status"},
			sections: []listSection{{"companies", []string{"company_id", "name", "status"}, DataSource.Companies}},
			build: func(r DataSource, id, status string) (map[string]any, error) {
				c, manager, err := r.LoadCompany(id)
				if err != nil {
					return nil, err
				}
				return publish.BuildCompany(c, manager, status), nil
			},
		},
		{
			kind: "driver", topicKey: "drivers", avroFile: "DriversGlobal.avsc",
			idFlag: "driver-id", idHelp: "Salesforce driver id from the database",
			desc: "Publish a driver message built from the database", statusHelp: "override the status, e.g. Active",
			idCol: "driver_id", descCols: []string{"company_id", "status"},
			sections: []listSection{
				{"drivers (salesforce_driver)", driverCols, DataSource.SalesforceDrivers},
				{"drivers (mapped brokers)", driverCols, DataSource.MappedDrivers},
			},
			build: func(r DataSource, id, status string) (map[string]any, error) {
				d, err := r.LoadDriver(id)
				if err != nil {
					return nil, err
				}
				return publish.BuildDriver(d, status), nil
			},
		},
		{
			kind: "vehicle", topicKey: "vehicles", avroFile: "Vehicle.avsc",
			idFlag: "vehicle-id", idHelp: "idcrm_vehicle_id from the database",
			desc: "Publish a vehicle message built from the database row", statusHelp: "override the status code",
			idCol: "idcrm_vehicle_id", descCols: []string{"company_id", "status"},
			sections: []listSection{{"vehicles", []string{"idcrm_vehicle_id", "company_name", "company_id", "status"}, DataSource.Vehicles}},
			build: func(r DataSource, id, status string) (map[string]any, error) {
				v, err := r.LoadVehicle(id)
				if err != nil {
					return nil, err
				}
				return publish.BuildVehicle(v, status), nil
			},
		},
	}
}

func findEntity(kind string) (entity, error) {
	for _, e := range entities() {
		if e.kind == kind {
			return e, nil
		}
	}
	return entity{}, fmt.Errorf("unknown kind %q", kind)
}

func (e entity) publishCommand() Command {
	return Command{Name: "publish-" + e.kind, Desc: e.desc, Run: func(a *App, args []string, out io.Writer) error {
		return a.runPublish(e, args, out)
	}}
}

func (a *App) runPublish(e entity, args []string, out io.Writer) error {
	fs := flag.NewFlagSet("publish-"+e.kind, flag.ContinueOnError)
	avroDir := fs.String("avro-dir", a.Cfg.AvroDir, "directory containing the .avsc files")
	status := fs.String("status", "", e.statusHelp)
	payloadFile := fs.String("payload-file", "", "publish this JSON payload instead of building one from the database")
	dryRun := fs.Bool("dry-run", false, "print the JSON payload and exit without publishing")
	id := fs.String(e.idFlag, "", e.idHelp+" (required unless --payload-file)")
	if done, err := parseFlags(fs, args, out); done {
		return err
	}

	var payload map[string]any
	if *payloadFile != "" {
		raw, err := os.ReadFile(*payloadFile)
		if err != nil {
			return err
		}
		if payload, err = decodePayload(string(raw)); err != nil {
			return err
		}
	} else {
		if *id == "" {
			return fmt.Errorf("--%s is required", e.idFlag)
		}
		var err error
		if payload, err = e.build(a.Repo, *id, *status); err != nil {
			return err
		}
	}
	if *dryRun {
		text, err := encodePayload(payload)
		if err != nil {
			return err
		}
		_, err = fmt.Fprint(out, jsonfmt.Colorize(text))
		return err
	}
	return a.send(e, payload, *avroDir, out)
}

// send encodes the payload with the entity's Avro schema and publishes it.
func (a *App) send(e entity, payload map[string]any, avroDir string, out io.Writer) error {
	schema, err := os.ReadFile(filepath.Join(avroDir, e.avroFile))
	if err != nil {
		return fmt.Errorf("read schema: %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), publishTimeout)
	defer cancel()
	id, err := a.Pub.Publish(ctx, a.Cfg.TopicPrefix+e.topicKey, string(schema), payload)
	if err != nil {
		return err
	}
	fmt.Fprintln(out, "published to", e.topicKey, "messageId", id)
	return nil
}

// buildAndSend builds the payload from the database and publishes it.
func (a *App) buildAndSend(kind, id, status string, out io.Writer) error {
	e, payload, err := a.buildPayload(kind, id, status)
	if err != nil {
		return err
	}
	return a.send(e, payload, a.Cfg.AvroDir, out)
}

func (a *App) buildPayload(kind, id, status string) (entity, map[string]any, error) {
	e, err := findEntity(kind)
	if err != nil {
		return e, nil, err
	}
	payload, err := e.build(a.Repo, id, status)
	return e, payload, err
}

func encodePayload(payload map[string]any) (string, error) {
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(payload); err != nil {
		return "", err
	}
	return b.String(), nil
}

func decodePayload(raw string) (map[string]any, error) {
	var payload map[string]any
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		return nil, fmt.Errorf("invalid payload JSON: %w", err)
	}
	return payload, nil
}
