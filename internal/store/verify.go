package store

// Section is one block of the verification report.
type Section struct {
	Title string
	Cols  []string
	Rows  []Row
}

// Verify reports the broker, vehicle, issue and event state resulting from the published messages.
func (r Repository) Verify(companyID string) ([]Section, error) {
	q := Lit(companyID)
	specs := []struct {
		title, sql string
		cols       []string
	}{
		{"company", `SELECT company_id, status FROM salesforce_company WHERE company_id=` + q,
			[]string{"company_id", "status"}},
		{"brokers", `SELECT b.id, b.code, b.endDate, b.terminationReason FROM broker b
JOIN salesforce_company_business_partner_mapping m ON m.business_partner_id=b.business_partner_id
WHERE m.company_id=` + q, []string{"id", "code", "endDate", "terminationReason"}},
		{"vehicles", `SELECT idcrm_vehicle_id, status FROM vehicle WHERE company_id=` + q,
			[]string{"idcrm_vehicle_id", "status"}},
		{"issues", `SELECT reference_type, reference_id, reason, details, timestamp FROM salesforce_issue_log
WHERE reference_id=` + q + ` OR reference_id IN (SELECT driver_id FROM salesforce_driver WHERE company_id=` + q + `)
ORDER BY timestamp`, []string{"reference_type", "reference_id", "reason", "details", "timestamp"}},
		{"events", `SELECT reference_id, event_reason_code, IF(computing_date_time IS NULL,'no','yes') AS computed
FROM salesforce_event_history WHERE reference_id=` + q, []string{"reference_id", "event_reason_code", "computed"}},
	}
	sections := make([]Section, 0, len(specs))
	for _, s := range specs {
		rows, err := r.Store.Query(s.sql)
		if err != nil {
			return nil, err
		}
		sections = append(sections, Section{Title: s.title, Cols: s.cols, Rows: rows})
	}
	return sections, nil
}
