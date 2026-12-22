package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCryptStringCommand(t *testing.T) {
	t.Setenv("TOMCAT_ENCRYPTION", "CCCCCCCCCCCCCCCC")
	t.Setenv("HORASPHERE_CONFIG_KEY", "AAAAAAAAAAAAAAAA")
	root := createTestHorasphereCheckout(t)
	tests := []struct {
		action, input, expected string
	}{
		{"encrypt", " spaced secret \n", "n64AkMI2GQlwEcm2vUY9sw==\n"},
		{"decrypt", "n64AkMI2GQlwEcm2vUY9sw==\n", " spaced secret \n"},
		{"", "1\n spaced secret \n", "n64AkMI2GQlwEcm2vUY9sw==\n"},
		{"", "2\nn64AkMI2GQlwEcm2vUY9sw==\n", " spaced secret \n"},
	}
	oldStdin := os.Stdin
	t.Cleanup(func() { os.Stdin = oldStdin })
	for _, test := range tests {
		input, err := os.CreateTemp(t.TempDir(), "input")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := input.WriteString(test.input); err != nil {
			t.Fatal(err)
		}
		if _, err := input.Seek(0, 0); err != nil {
			t.Fatal(err)
		}
		os.Stdin = input
		var out bytes.Buffer
		args := []string{"crypt-string", "--horasphere-dir", root}
		if test.action != "" {
			args = append(args, test.action)
		}
		err = (&App{}).Execute(args, &out)
		input.Close()
		if err != nil || out.String() != test.expected {
			t.Fatalf("%s: got %q, want %q; err=%v", test.action, out.String(), test.expected, err)
		}
	}
}

func TestReadStringInput(t *testing.T) {
	for _, test := range []struct {
		input, expected string
	}{
		{" secret \n", " secret "},
		{"secret\r\n", "secret"},
		{"secret\r", "secret\r"},
		{"\n", ""},
	} {
		got, err := readStringInput(strings.NewReader(test.input))
		if err != nil || got != test.expected {
			t.Fatalf("got %q, want %q; err=%v", got, test.expected, err)
		}
	}
	if _, err := readStringInput(strings.NewReader("")); err == nil {
		t.Fatal("empty input must fail")
	}
	if _, err := readStringInput(strings.NewReader(strings.Repeat("x", 1<<20+1))); err == nil {
		t.Fatal("oversized input must fail")
	}
}

func TestCryptStringRejectsInvalidCiphertext(t *testing.T) {
	var out bytes.Buffer
	if err := cryptString("decrypt", "@@@@@@@@@@@@@@@@", "invalid", &out, true); err == nil {
		t.Fatal("invalid ciphertext must fail")
	}

	if out.Len() != 0 {
		t.Fatalf("unexpected output: %q", out.String())
	}
}

func TestCryptStringShowsInputAndOutput(t *testing.T) {
	tests := []struct {
		action, input, want string
	}{
		{"encrypt", " spaced secret ", "Avant :  spaced secret \nAprès : n64AkMI2GQlwEcm2vUY9sw==\n"},
		{"decrypt", "n64AkMI2GQlwEcm2vUY9sw==", "Avant : n64AkMI2GQlwEcm2vUY9sw==\nAprès :  spaced secret \n"},
	}
	for _, test := range tests {
		var out bytes.Buffer
		err := cryptString(test.action, "@@@@@@@@@@@@@@@@", test.input, &out, true)
		if err != nil || out.String() != test.want {
			t.Fatalf("%s: got %q, want %q; err=%v", test.action, out.String(), test.want, err)
		}
	}
}

func TestEndpointKeyReadsPrivateResponses(t *testing.T) {
	root := createTestHorasphereCheckout(t)
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("TOMCAT_ENCRYPTION", "")
	t.Setenv("HORASPHERE_CONFIG_KEY", "")
	path := filepath.Join(dir, "responses.txt")
	content := "TOMCAT_ENCRYPTION=CCCCCCCCCCCCCCCC\nHORASPHERE_CONFIG_KEY=AAAAAAAAAAAAAAAA\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	key, err := endpointKey(root)
	if err != nil || key != "@@@@@@@@@@@@@@@@" {
		t.Fatalf("unexpected key or error: %q, %v", key, err)
	}
	t.Setenv("TOMCAT_ENCRYPTION", "AAAAAAAAAAAAAAAA")
	key, err = endpointKey(root)
	if err != nil || key != "BBBBBBBBBBBBBBBB" {
		t.Fatalf("environment variable did not override response: %q, %v", key, err)
	}
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := endpointKey(root); err == nil || !strings.Contains(err.Error(), "only to its owner") {
		t.Fatalf("expected insecure permissions error, got %v", err)
	}
}
