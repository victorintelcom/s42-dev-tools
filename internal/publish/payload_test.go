package publish

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/apache/pulsar-client-go/pulsar"

	"pulsar-dev-tool/internal/config"
	"pulsar-dev-tool/internal/store"
)

// avroDir resolves the schema directory relative to the repository root (two levels above this package).
func avroDir() string {
	dir := config.FromEnv(os.Getenv).AvroDir
	if filepath.IsAbs(dir) {
		return dir
	}
	return filepath.Join("..", "..", dir)
}

func encode(t *testing.T, file string, payload map[string]any) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(avroDir(), file))
	if err != nil {
		t.Skipf("schema not available: %v", err)
	}
	if _, err := pulsar.NewAvroSchema(string(raw), nil).Encode(payload); err != nil {
		t.Fatalf("%s payload does not match the schema: %v", file, err)
	}
}

func TestCompanyPayloadMatchesSchema(t *testing.T) {
	c := store.Row{"company_id": "C1", "name": "Acme", "status": "Active", "station_codes_assignments": "ST1,ST2",
		"last_modified_date_time": "2026-10-20 16:00:00"}
	manager := store.Row{"driver_id": "D1", "driver_no": "7", "first_name": "A", "last_name": "B", "email": "a@b.c"}
	encode(t, "CompaniesGlobal.avsc", BuildCompany(c, manager, "Inactive"))
	encode(t, "CompaniesGlobal.avsc", BuildCompany(store.Row{"company_id": "C2"}, nil, ""))
}

func TestDriverPayloadMatchesSchema(t *testing.T) {
	full := store.Row{"driver_id": "D1", "driver_no": "7", "horasphere_id": "b1,b2", "status": "Active",
		"first_name": "A", "last_name": "B", "email": "a@b.c", "mobile_phone_number": "555",
		"company_id": "C1", "driver_manager_id": "M1", "station_codes_assignments": "ST1",
		"gender": "M", "birth_date": "1990-01-01", "address_line_1": "1 Rue", "city": "Montreal",
		"last_modified_date_time": "2026-10-20 16:00:00"}
	encode(t, "DriversGlobal.avsc", BuildDriver(full, "Inactive"))
	encode(t, "DriversGlobal.avsc", BuildDriver(store.Row{"driver_id": "D2"}, ""))
}

func TestVehiclePayloadMatchesSchema(t *testing.T) {
	encode(t, "Vehicle.avsc", BuildVehicle(
		store.Row{"vehicle_id": "V1", "vin": "X", "license_plate": "P", "status_code": "Active", "company_id": "C1"}, ""))
}

// payloads are edited as JSON in the TUI, so a JSON round trip must still encode.
func TestPayloadSurvivesJSONRoundTrip(t *testing.T) {
	c := store.Row{"company_id": "C1", "name": "Acme", "status": "Active", "station_codes_assignments": "ST1,ST2"}
	manager := store.Row{"driver_id": "D1", "first_name": "A", "last_name": "B", "email": "a@b.c"}
	raw, err := json.Marshal(BuildCompany(c, manager, ""))
	if err != nil {
		t.Fatal(err)
	}
	var payload map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatal(err)
	}
	encode(t, "CompaniesGlobal.avsc", payload)
}

func TestSplitCSV(t *testing.T) {
	if got := SplitCSV(" a, b;;c ,"); !reflect.DeepEqual(got, []string{"a", "b", "c"}) {
		t.Fatalf("got %#v", got)
	}
	if got := SplitCSV(""); got == nil || len(got) != 0 {
		t.Fatalf("empty input must give an empty, non-nil slice, got %#v", got)
	}
}

func TestISOOf(t *testing.T) {
	for in, want := range map[string]string{
		"2026-10-20 16:00:00":     "2026-10-20T16:00:00.000Z",
		"2026-10-20 16:00:00.123": "2026-10-20T16:00:00.123Z",
	} {
		if got := ISOOf(in); got != want {
			t.Errorf("ISOOf(%q) = %q, want %q", in, got, want)
		}
	}
	if ISOOf("") == "" {
		t.Error("empty input must default to now")
	}
}
