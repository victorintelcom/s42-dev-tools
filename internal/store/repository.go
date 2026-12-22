package store

import (
	"errors"
	"fmt"
)

// ErrNotFound matches (errors.Is) the errors returned by the Load* methods when the row does not exist.
var ErrNotFound = errors.New("not found")

type notFound string

func (n notFound) Error() string      { return string(n) }
func (notFound) Is(target error) bool { return target == ErrNotFound }

// driverFromBrokerSQL builds driver columns from the broker linked through the driver/broker mapping.
const driverFromBrokerSQL = `SELECT m.driver_id, b.id AS horasphere_id, b.code AS driver_no,
  b.driverFirstName AS first_name, b.driverLastName AS last_name, b.emailAddress AS email,
  b.telCell AS mobile_phone_number, b.language AS preferred_language, b.gender,
  IF(b.endDate IS NULL OR b.endDate > CURDATE(), 'Active', 'Inactive') AS status,
  cm.company_id
FROM salesforce_driver_broker_mapping m
JOIN broker b ON b.id = m.broker_id
LEFT JOIN salesforce_company_business_partner_mapping cm ON cm.business_partner_id = b.business_partner_id`

// Repository holds every query the tool runs against the Horasphere database.
type Repository struct{ Store Store }

// listWithCompany selects cols from source (aliased x) plus the company name.
func (r Repository) listWithCompany(cols, source, idCol string, limit int) ([]Row, error) {
	return r.Store.Query(fmt.Sprintf(`SELECT %s, c.name AS company_name FROM %s x LEFT JOIN salesforce_company c ON c.company_id = x.company_id ORDER BY x.%s LIMIT %d`, cols, source, idCol, limit))
}

func (r Repository) Companies(limit int) ([]Row, error) {
	return r.Store.Query(fmt.Sprintf(`SELECT company_id, name, status FROM salesforce_company ORDER BY company_id LIMIT %d`, limit))
}

const driverCols = `x.driver_id, x.driver_no, x.company_id, x.status`

func (r Repository) SalesforceDrivers(limit int) ([]Row, error) {
	return r.listWithCompany(driverCols, "salesforce_driver", "driver_id", limit)
}

func (r Repository) MappedDrivers(limit int) ([]Row, error) {
	return r.listWithCompany(driverCols, "("+driverFromBrokerSQL+")", "driver_id", limit)
}

func (r Repository) Vehicles(limit int) ([]Row, error) {
	return r.listWithCompany(`x.idcrm_vehicle_id, x.company_id, x.status`, "vehicle", "idcrm_vehicle_id", limit)
}

// LoadCompany returns the company and its driver manager (nil when it has none).
func (r Repository) LoadCompany(id string) (company, manager Row, err error) {
	company, err = One(r.Store, `SELECT company_id, name, driver_manager_id, station_codes_assignments, status, last_modified_date_time
FROM salesforce_company WHERE company_id=`+Lit(id))
	if err != nil {
		return nil, nil, err
	}
	if company == nil {
		return nil, nil, notFound(fmt.Sprintf("company %q not found in salesforce_company (see 'list')", id))
	}
	if mid := company["driver_manager_id"]; mid != "" {
		if manager, err = r.findDriver(mid); err != nil {
			return nil, nil, err
		}
	}
	return company, manager, nil
}

// LoadDriver prefers the stored Salesforce driver and falls back to the mapped broker.
func (r Repository) LoadDriver(id string) (Row, error) {
	d, err := r.findDriver(id)
	if err != nil {
		return nil, err
	}
	if d == nil {
		return nil, notFound(fmt.Sprintf("driver %q not found in salesforce_driver or the driver/broker mapping (see 'list')", id))
	}
	return d, nil
}

func (r Repository) findDriver(id string) (Row, error) {
	q := Lit(id)
	d, err := One(r.Store, `SELECT driver_id, driver_manager_id, company_id, station_codes_assignments, last_modified_date_time,
  status, first_name, last_name, gender, birth_date, email, mobile_phone_number, mobile_device_type,
  home_phone_number, preferred_language, address_line_1, address_line_2, city, state_province_code,
  postal_code, country_code, available_start_date, horasphere_id, driver_no
FROM salesforce_driver WHERE driver_id=`+q)
	if err != nil || d != nil {
		return d, err
	}
	return One(r.Store, driverFromBrokerSQL+" WHERE m.driver_id="+q)
}

func (r Repository) LoadVehicle(id string) (Row, error) {
	v, err := One(r.Store, `SELECT idcrm_vehicle_id AS vehicle_id, vin, plate_number AS license_plate,
  status AS status_code, company_id FROM vehicle WHERE idcrm_vehicle_id=`+Lit(id))
	if err != nil {
		return nil, err
	}
	if v == nil {
		return nil, notFound(fmt.Sprintf("vehicle %q not found (see 'list')", id))
	}
	return v, nil
}

// DriverIDForCompany returns one driver id of the company (stored or mapped), or "" when there is none.
func (r Repository) DriverIDForCompany(companyID string) (string, error) {
	q := Lit(companyID)
	row, err := One(r.Store, `SELECT driver_id FROM salesforce_driver WHERE company_id=`+q+`
UNION SELECT driver_id FROM (`+driverFromBrokerSQL+`) d WHERE company_id=`+q+` LIMIT 1`)
	if err != nil || row == nil {
		return "", err
	}
	return row["driver_id"], nil
}
