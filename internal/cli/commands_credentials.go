package cli

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/xml"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"s42-dev-tools/internal/store"
)

const credentialQuery = `SELECT HEX(c.id) AS credential_id, HEX(c.endpoint) AS endpoint, COALESCE(HEX(c.username),'') AS username, COALESCE(HEX(c.password),'') AS password, COALESCE(HEX(MIN(a.address)),'') AS address, COUNT(a.id) AS address_count FROM endpoint_credential c LEFT JOIN endpoint_address a ON a.endpoint=c.endpoint AND a.address_type='DEFAULT' GROUP BY c.id,c.endpoint,c.username,c.password ORDER BY c.endpoint,c.id`

var soapEndpointName = regexp.MustCompile(`^PROGRESSION_AMAZON(?:_TEST)?(?:_(?:EAST|WEST|ON|QC|US_EAST|RESCUE)[0-9]*)?$`)
var safeEndpointName = regexp.MustCompile(`^[A-Za-z0-9_]{1,128}$`)

type endpointCredential struct {
	endpoint, username, encrypted, address string
	addressCount                           int
}

func cmdTestCredentials(a *App, args []string, out io.Writer) error {
	fs := flag.NewFlagSet("test-credentials", flag.ContinueOnError)
	environment := fs.String("environment", "", "database: LOCALHOST, STG_CAN, INT, or CAN_PROD (required)")
	execute := fs.Bool("execute", false, "perform real SOAP logins (otherwise inventory only)")
	horasphereDir := fs.String("horasphere-dir", "../horasphere-intelcom-web", "Horasphere source checkout")
	if done, err := parseFlags(fs, args, out); done {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected positional arguments")
	}
	if !validCredentialEnvironment(*environment) {
		return fmt.Errorf("select --environment LOCALHOST, STG_CAN, INT, or CAN_PROD")
	}
	return a.testCredentials(*environment, *horasphereDir, *execute, out)
}

func validCredentialEnvironment(env string) bool {
	return env == "LOCALHOST" || env == "STG_CAN" || env == "INT" || env == "CAN_PROD"
}

func (a *App) TestCredentials(env string, out io.Writer) error {
	return a.testCredentials(env, "../horasphere-intelcom-web", true, out)
}

func (a *App) testCredentials(env, horasphereDir string, execute bool, out io.Writer) error {
	if !validCredentialEnvironment(env) {
		return fmt.Errorf("unknown database environment")
	}
	var key string
	var err error
	if execute {
		key, err = a.endpointKeyForTUI(horasphereDir)
		if err != nil {
			return err
		}
	}
	rows, err := a.readEndpointCredentials(env)
	if err != nil {
		return err
	}
	client := &http.Client{
		Transport: &http.Transport{},
		Timeout:   10 * time.Second,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	defer client.CloseIdleConnections()
	return reportCredentials(rows, key, execute, client, out)
}

func (a *App) readEndpointCredentials(env string) ([]endpointCredential, error) {
	if env == "LOCALHOST" {
		if a.Docker == nil {
			return nil, fmt.Errorf("Docker is not configured")
		}
		output, _, err := a.Docker.Run(credentialQuery, "exec", "-i", a.Cfg.DBContainer, "sh", "-c",
			`mysql -uroot -p"$MYSQL_ROOT_PASSWORD" --init-command="SET SESSION TRANSACTION READ ONLY" --default-character-set=utf8mb4 -B "$1"`,
			"sh", a.Cfg.DBName)
		if err != nil {
			return nil, fmt.Errorf("query local credentials: %w (check the local Docker database)", err)
		}
		return parseCredentialOutput(output)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("find database helper: %w", err)
	}
	scripts := map[string]string{
		"INT": "skill-int-db.sh", "STG_CAN": "skill-stg-canada-netherland-db.sh",
		"CAN_PROD": "skill-prd-canada-netherland-db.sh",
	}
	helper := filepath.Join(home, ".copilot", "skills", "horasphere-db-helper", scripts[env])
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, helper, "query", credentialQuery)
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		switch name {
		case "DB_HOST", "DB_NAME", "LOCAL_PORT", "AWS_PROFILE", "AWS_REGION", "EICE_INSTANCE", "EICE_ENDPOINT", "DB_USER", "DB_PASS", "TUNNEL_MODE":
			continue
		}
		cmd.Env = append(cmd.Env, entry)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("query %s credentials with database helper: %w (check tunnel, SSO and Keychain)", env, err)
	}
	return parseCredentialOutput(stdout.String())
}

func parseCredentialOutput(output string) ([]endpointCredential, error) {
	const header = "credential_id\tendpoint\tusername\tpassword\taddress\taddress_count"
	lines := strings.Split(output, "\n")
	start := -1
	for i, line := range lines {
		if strings.TrimSuffix(line, "\r") == header {
			start = i + 1
			break
		}
	}
	if start < 0 {
		return nil, fmt.Errorf("credential query returned an unexpected format")
	}
	var rows []store.Row
	for _, line := range lines[start:] {
		if line == "" {
			continue
		}
		fields := strings.Split(strings.TrimSuffix(line, "\r"), "\t")
		if len(fields) != 6 {
			return nil, fmt.Errorf("credential query returned a malformed row")
		}
		rows = append(rows, store.Row{"credential_id": fields[0], "endpoint": fields[1], "username": fields[2], "password": fields[3], "address": fields[4], "address_count": fields[5]})
	}
	return decodeCredentialRows(rows)
}

func decodeCredentialRows(input []store.Row) ([]endpointCredential, error) {
	var rows []endpointCredential
	for _, row := range input {
		var decoded [4]string
		for i, field := range []string{"endpoint", "username", "password", "address"} {
			value, err := hex.DecodeString(row[field])
			if err != nil {
				return nil, fmt.Errorf("credential query returned invalid data")
			}
			decoded[i] = string(value)
		}
		count, err := strconv.Atoi(row["address_count"])
		if err != nil || count < 0 {
			return nil, fmt.Errorf("credential query returned an invalid address count")
		}
		rows = append(rows, endpointCredential{endpoint: decoded[0], username: decoded[1], encrypted: decoded[2], address: decoded[3], addressCount: count})
	}
	return rows, nil
}

func reportCredentials(rows []endpointCredential, key string, execute bool, client *http.Client, out io.Writer) error {
	counts := make(map[string]int)
	var okCount, skipped, failed int
	passwords := make([]string, len(rows))
	preflight := make([]string, len(rows))
	blocked := false
	if execute {
		for i, row := range rows {
			if credentialSkipReason(row) != "" {
				continue
			}
			if row.username == "" || row.encrypted == "" {
				preflight[i] = "ERROR: missing credential"
				blocked = true
				continue
			}
			password, err := decryptHorasphereValue(key, row.encrypted)
			if err != nil {
				preflight[i] = "ERROR: cannot decrypt credential"
				blocked = true
				continue
			}
			passwords[i] = password
		}
	}
	for i, row := range rows {
		name := row.endpoint
		if !safeEndpointName.MatchString(name) {
			name = "(invalid endpoint)"
		}
		counts[name]++
		status := credentialSkipReason(row)
		switch {
		case status != "":
		case !execute:
			status = "NOT TESTED: use --execute to perform the login"
		case preflight[i] != "":
			status = preflight[i]
		case blocked:
			status = "NOT TESTED: credential preflight failed"
		default:
			status = progressionLogin(client, row.address, row.username, passwords[i])
		}
		switch {
		case status == "OK":
			okCount++
		case strings.HasPrefix(status, "NOT TESTED:"):
			skipped++
		default:
			failed++
		}
		if _, err := fmt.Fprintf(out, "%s #%d: %s\n  URL: %s\n", name, counts[name], status, credentialDisplayURL(row)); err != nil {
			return err
		}
	}
	if _, err := fmt.Fprintf(out, "Total: %d; OK: %d; not tested: %d; errors: %d\n", len(rows), okCount, skipped, failed); err != nil {
		return err
	}
	if failed > 0 {
		return fmt.Errorf("%d credential checks failed or were inconclusive", failed)
	}
	return nil
}

func credentialDisplayURL(row endpointCredential) string {
	if row.addressCount == 0 {
		return "(no address)"
	}
	if row.addressCount != 1 {
		return "(multiple addresses)"
	}
	u, err := url.Parse(row.address)
	if err != nil || u.Scheme == "" || u.Hostname() == "" || u.Opaque != "" {
		return "(invalid URL)"
	}
	redacted := u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != ""
	u.User, u.RawQuery, u.Fragment, u.RawFragment = nil, "", "", ""
	u.ForceQuery = false
	display := u.String()
	if redacted {
		display += " (sensitive parts omitted)"
	}
	return display
}

func credentialSkipReason(row endpointCredential) string {
	switch {
	case !safeEndpointName.MatchString(row.endpoint):
		return "NOT TESTED: invalid endpoint name"
	case !soapEndpointName.MatchString(row.endpoint):
		return "NOT TESTED: unsupported authentication"
	case row.addressCount != 1:
		return "NOT TESTED: missing or ambiguous address"
	}
	u, err := url.Parse(row.address)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
		return "NOT TESTED: address is not a valid HTTPS URL"
	}
	return ""
}

type soapCredentials struct {
	Username      string `xml:"Username,attr,omitempty"`
	Password      string `xml:"Password,attr,omitempty"`
	SessionID     string `xml:"SessionID,attr,omitempty"`
	DeviceID      string `xml:"DeviceID,attr,omitempty"`
	ClientVersion string `xml:"ClientVersion,attr,omitempty"`
}

type soapEnvelope struct {
	XMLName xml.Name `xml:"http://schemas.xmlsoap.org/soap/envelope/ Envelope"`
	Body    soapBody `xml:"http://schemas.xmlsoap.org/soap/envelope/ Body"`
}

type soapBody struct {
	LoginResponse *struct {
		Credentials soapCredentials `xml:"http://message.v1.ws.progression.diffusion.cc credentials"`
	} `xml:"http://message.v1.ws.progression.diffusion.cc LoginResponse"`
	LogoutResponse *struct{} `xml:"http://message.v1.ws.progression.diffusion.cc LogoutResponse"`
}

func progressionLogin(client *http.Client, address, username, password string) string {
	session, status := progressionRequest(client, address, "Login", soapCredentials{Username: username, Password: password})
	if status != "OK" {
		return status
	}
	_, status = progressionRequest(client, address, "Logout", session)
	if status != "OK" {
		return "ERROR: login succeeded but session logout failed"
	}
	return "OK"
}

func progressionRequest(client *http.Client, address, action string, credentials soapCredentials) (soapCredentials, string) {
	payload := struct {
		XMLName     xml.Name
		Credentials soapCredentials `xml:"http://message.v1.ws.progression.diffusion.cc credentials"`
	}{XMLName: xml.Name{Space: "http://message.v1.ws.progression.diffusion.cc", Local: action + "Request"}, Credentials: credentials}
	body, err := xml.Marshal(payload)
	if err != nil {
		return soapCredentials{}, "ERROR: cannot encode SOAP request"
	}
	var requestBody bytes.Buffer
	requestBody.WriteString(`<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body>`)
	requestBody.Write(body)
	requestBody.WriteString(`</soap:Body></soap:Envelope>`)
	req, err := http.NewRequest(http.MethodPost, address, &requestBody)
	if err != nil {
		return soapCredentials{}, "ERROR: invalid request"
	}
	req.Header.Set("Content-Type", "text/xml; charset=utf-8")
	req.Header.Set("SOAPAction", `"`+strings.ToLower(action)+`"`)
	resp, err := client.Do(req)
	if err != nil {
		return soapCredentials{}, "ERROR: connection or TLS failure"
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return soapCredentials{}, "ERROR: authentication rejected"
	}
	if resp.StatusCode != http.StatusOK {
		return soapCredentials{}, fmt.Sprintf("ERROR: service returned HTTP %d", resp.StatusCode)
	}
	var envelope soapEnvelope
	if err := xml.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&envelope); err != nil {
		return soapCredentials{}, "ERROR: invalid SOAP response"
	}
	if action == "Login" && envelope.Body.LoginResponse != nil && envelope.Body.LoginResponse.Credentials.SessionID != "" {
		return envelope.Body.LoginResponse.Credentials, "OK"
	}
	if action == "Logout" && envelope.Body.LogoutResponse != nil {
		return soapCredentials{}, "OK"
	}
	return soapCredentials{}, "ERROR: unexpected SOAP response"
}
