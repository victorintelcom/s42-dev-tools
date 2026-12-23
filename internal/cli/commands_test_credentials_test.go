package cli

import (
	"bytes"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCredentialReportTestsSOAPAndSkipsUnsupported(t *testing.T) {
	var actions []string
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		action := strings.Trim(r.Header.Get("SOAPAction"), `"`)
		actions = append(actions, action)
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
			return
		}
		var request soapEnvelopeRequest
		if err := xml.Unmarshal(body, &request); err != nil {
			t.Error(err)
			return
		}
		w.Header().Set("Content-Type", "text/xml")
		switch action {
		case "login":
			if request.Body.Login.Credentials.Username != "test-user" || request.Body.Login.Credentials.Password != " spaced secret " {
				t.Errorf("unexpected login credentials in test request: %s", body)
			}
			fmt.Fprint(w, `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><m:LoginResponse xmlns:m="http://message.v1.ws.progression.diffusion.cc"><m:credentials SessionID="test-session" Username="test-user"/></m:LoginResponse></s:Body></s:Envelope>`)
		case "logout":
			if request.Body.Logout.Credentials.SessionID != "test-session" {
				t.Errorf("logout did not use the returned test session: %s", body)
			}
			fmt.Fprint(w, `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><m:LogoutResponse xmlns:m="http://message.v1.ws.progression.diffusion.cc"/></s:Body></s:Envelope>`)
		default:
			t.Error("unexpected SOAP action")
		}
	}))
	defer server.Close()
	rows := []endpointCredential{
		{endpoint: "PROGRESSION_AMAZON_TEST_QC", username: "test-user", encrypted: "n64AkMI2GQlwEcm2vUY9sw==", address: server.URL, addressCount: 1},
		{endpoint: "INTELCOM_EXPORT_REST_TEST", address: server.URL, addressCount: 1},
		{endpoint: "PROGRESSION_AMAZON_TEST", address: "http://example.test", addressCount: 1},
	}
	var out bytes.Buffer
	if err := reportCredentials(rows, "@@@@@@@@@@@@@@@@", true, server.Client(), &out); err != nil {
		t.Fatal(err)
	}
	if strings.Join(actions, ",") != "login,logout" {
		t.Fatalf("unexpected actions: %v", actions)
	}
	if !strings.Contains(out.String(), "OK: 1; not tested: 2; errors: 0") {
		t.Fatalf("unexpected report: %s", out.String())
	}
	for _, secret := range []string{"test-user", "spaced secret", "test-session", "n64AkMI2GQlwEcm2vUY9sw=="} {
		if strings.Contains(out.String(), secret) {
			t.Fatal("report exposed a secret")
		}
	}
}

type soapEnvelopeRequest struct {
	Body struct {
		Login struct {
			Credentials soapCredentials `xml:"credentials"`
		} `xml:"LoginRequest"`
		Logout struct {
			Credentials soapCredentials `xml:"credentials"`
		} `xml:"LogoutRequest"`
	} `xml:"Body"`
}

func TestCredentialPreflightPreventsAllLoginsOnDecryptionFailure(t *testing.T) {
	rows := []endpointCredential{
		{endpoint: "PROGRESSION_AMAZON_TEST_QC", username: "user", encrypted: "n64AkMI2GQlwEcm2vUY9sw==", address: "https://example.test", addressCount: 1},
		{endpoint: "PROGRESSION_AMAZON_TEST_ON", username: "user", encrypted: "invalid", address: "https://example.test", addressCount: 1},
	}
	var out bytes.Buffer
	if err := reportCredentials(rows, "@@@@@@@@@@@@@@@@", true, &http.Client{}, &out); err == nil {
		t.Fatal("decryption failure must fail the check")
	}
	if !strings.Contains(out.String(), "NOT TESTED: credential preflight failed") || !strings.Contains(out.String(), "ERROR: cannot decrypt credential") {
		t.Fatalf("unexpected report: %s", out.String())
	}
}

func TestParseCredentialOutputAndDryRun(t *testing.T) {
	h := func(s string) string { return hex.EncodeToString([]byte(s)) }
	output := "tunnel ready\ncredential_id\tendpoint\tusername\tpassword\taddress\taddress_count\n" +
		strings.Join([]string{h("id"), h("PROGRESSION_AMAZON_TEST"), h("user"), h("password"), h("https://example.test"), "1"}, "\t") + "\n"
	rows, err := parseCredentialOutput(output)
	if err != nil || len(rows) != 1 {
		t.Fatalf("parse failed: %v", err)
	}
	var out bytes.Buffer
	if err := reportCredentials(rows, "", false, &http.Client{}, &out); err != nil || !strings.Contains(out.String(), "use --execute") {
		t.Fatalf("dry run failed: %v", err)
	}
	if _, err := parseCredentialOutput("unexpected output"); err == nil {
		t.Fatal("missing header must fail")
	}
}

type credentialTestDocker struct {
	keys    fakeKeyDocker
	queried bool
	missing bool
}

func (d *credentialTestDocker) Run(stdin string, args ...string) (string, string, error) {
	if stdin == credentialQuery {
		d.queried = true
		return "credential_id\tendpoint\tusername\tpassword\taddress\taddress_count\n", "", nil
	}
	if d.missing && len(args) > 1 && args[0] == "container" && args[1] == "ls" {
		return "", "", nil
	}
	return d.keys.Run(stdin, args...)
}

func TestCredentialTestUsesDockerEncryptionKeys(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("TOMCAT_ENCRYPTION", "")
	t.Setenv("HORASPHERE_CONFIG_KEY", "")
	root := createTestHorasphereCheckout(t)
	d := &credentialTestDocker{}
	var out bytes.Buffer
	if err := (&App{Docker: d}).testCredentials("LOCALHOST", root, true, &out); err != nil {
		t.Fatal(err)
	}
	if !d.queried || !strings.Contains(strings.Join(d.keys.calls, "\n"), "--skip-column-names") {
		t.Fatal("test must load the active keys from Docker before querying credentials")
	}
}

func TestCredentialTestMissingKeysFailsBeforeQuery(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("TOMCAT_ENCRYPTION", "")
	t.Setenv("HORASPHERE_CONFIG_KEY", "")
	d := &credentialTestDocker{missing: true}
	err := (&App{Docker: d}).testCredentials("LOCALHOST", t.TempDir(), true, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "TOMCAT_ENCRYPTION") || d.queried {
		t.Fatalf("missing keys must be reported before database access: %v", err)
	}
	if err := (&App{Docker: d}).testCredentials("LOCALHOST", t.TempDir(), false, io.Discard); err != nil || !d.queried {
		t.Fatalf("inventory must not require encryption keys: %v", err)
	}
}

func TestCredentialReportShowsSafeURLs(t *testing.T) {
	rows := []endpointCredential{
		{endpoint: "PROGRESSION_AMAZON_TEST", address: "https://user:pass@example.test/ws?token=secret#fragment", addressCount: 1},
		{endpoint: "INTELCOM_EXPORT_REST_TEST", address: "https://example.test/api", addressCount: 1},
		{endpoint: "PROGRESSION_AMAZON_TEST_ON", addressCount: 0},
		{endpoint: "PROGRESSION_AMAZON_TEST_QC", address: "https://example.test/ws", addressCount: 2},
		{endpoint: "PROGRESSION_AMAZON_TEST_WEST", address: "not a URL", addressCount: 1},
	}
	var out bytes.Buffer
	if err := reportCredentials(rows, "", false, &http.Client{}, &out); err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{
		"URL: https://example.test/ws (sensitive parts omitted)",
		"URL: https://example.test/api",
		"URL: (no address)",
		"URL: (multiple addresses)",
		"URL: (invalid URL)",
	} {
		if !strings.Contains(out.String(), expected) {
			t.Errorf("missing %q in result", expected)
		}
	}
	for _, secret := range []string{"user", "pass", "token", "secret", "fragment"} {
		if strings.Contains(out.String(), secret) {
			t.Errorf("result contains sensitive URL component %q", secret)
		}
	}
}
