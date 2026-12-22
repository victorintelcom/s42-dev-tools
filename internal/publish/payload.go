// Package publish builds Avro message payloads from database rows and publishes them to Pulsar.
package publish

import (
	"strings"
	"time"

	"pulsar-dev-tool/internal/store"
)

const driverAddressType = "idc.relationship_management.drivers_global.Address"

// Union wraps a value for goavro's textual encoding of ["null", T] unions.
func Union(avroType string, v any) any { return map[string]any{avroType: v} }

// SplitCSV splits on commas and semicolons, trimming blanks.
func SplitCSV(s string) []string {
	out := []string{}
	for _, p := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ';' }) {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func nowISO() string { return time.Now().UTC().Format("2006-01-02T15:04:05.000Z") }

// ISOOf converts a MySQL datetime to the ISO format used in the messages (now when empty).
func ISOOf(s string) string {
	if s == "" {
		return nowISO()
	}
	s = strings.Replace(s, " ", "T", 1)
	if !strings.Contains(s, ".") {
		s += ".000"
	}
	return s + "Z"
}

func orDefault(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

// setOptional adds a ["null","string"] field only when the value exists.
func setOptional(payload map[string]any, field, value string) {
	if value != "" {
		payload[field] = Union("string", value)
	}
}

func BuildCompany(c, manager store.Row, statusOverride string) map[string]any {
	name := orDefault(c["name"], c["company_id"])
	payload := map[string]any{
		"event_reason_code": "LOCAL_TEST",
		// the database does not store the company number or billing address
		"company_no":   c["company_id"],
		"company_id":   c["company_id"],
		"company_name": name,
		"status":       orDefault(statusOverride, c["status"]),
		"legal_name":   name,
		"billing_address": map[string]any{
			"address_line_1": "", "address_line_2": "", "city": "", "state_province_code": "",
			"postal_code": "", "country_code": "",
		},
		"last_modified_date_time": Union("string", ISOOf(c["last_modified_date_time"])),
	}
	if codes := SplitCSV(c["station_codes_assignments"]); len(codes) > 0 {
		payload["station_codes_assignments"] = Union("array", codes)
	}
	if manager != nil {
		payload["driver_managers"] = Union("array", []any{map[string]any{
			"driver_manager_no":         orDefault(manager["driver_no"], manager["driver_id"]),
			"driver_manager_id":         manager["driver_id"],
			"driver_manager_first_name": manager["first_name"],
			"driver_manager_last_name":  manager["last_name"],
			"driver_manager_email":      manager["email"],
		}})
	}
	return payload
}

func BuildDriver(d store.Row, statusOverride string) map[string]any {
	payload := map[string]any{
		"event_reason_code":       "LOCAL_TEST",
		"driver_no":               orDefault(d["driver_no"], d["driver_id"]),
		"driver_id":               d["driver_id"],
		"_horasphere_id":          SplitCSV(d["horasphere_id"]),
		"status":                  orDefault(statusOverride, d["status"]),
		"first_name":              d["first_name"],
		"last_name":               d["last_name"],
		"email":                   d["email"],
		"mobile_phone_number":     d["mobile_phone_number"],
		"last_modified_date_time": Union("string", ISOOf(d["last_modified_date_time"])),
	}
	for _, f := range []string{"company_id", "driver_manager_id", "gender", "birth_date",
		"mobile_device_type", "home_phone_number", "preferred_language", "available_start_date"} {
		setOptional(payload, f, d[f])
	}
	if codes := SplitCSV(d["station_codes_assignments"]); len(codes) > 0 {
		payload["station_codes_assignments"] = Union("array", codes)
	}
	address := map[string]any{}
	for _, f := range []string{"address_line_1", "address_line_2", "city", "state_province_code",
		"postal_code", "country_code"} {
		setOptional(address, f, d[f])
	}
	if len(address) > 0 {
		payload["mailing_address"] = Union(driverAddressType, address)
	}
	return payload
}

func BuildVehicle(v store.Row, statusOverride string) map[string]any {
	return map[string]any{
		"vehicle_id":    v["vehicle_id"],
		"vin":           v["vin"],
		"license_plate": v["license_plate"],
		"status_code":   orDefault(statusOverride, v["status_code"]),
		"company_id":    v["company_id"],
	}
}
