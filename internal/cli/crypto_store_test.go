package cli

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"s42-dev-tools/internal/docker"
)

type fakeKeyDocker struct {
	calls []string
	sql   string
}

func (d *fakeKeyDocker) Run(stdin string, args ...string) (string, string, error) {
	cmd := strings.Join(args, " ")
	d.calls = append(d.calls, cmd)
	switch {
	case strings.HasPrefix(cmd, "container ls"):
		return cryptoContainer, "", nil
	case strings.HasPrefix(cmd, "inspect"):
		return "true|true", "", nil
	case strings.Contains(cmd, "mariadb-admin"):
		return "", "", nil
	case strings.Contains(cmd, "--skip-column-names"):
		return "43434343434343434343434343434343\t41414141414141414141414141414141\n", "", nil
	case strings.Contains(cmd, "mariadb -u root"):
		d.sql = stdin
		return "", "", nil
	default:
		return "", "", errors.New("unexpected docker command")
	}
}

func TestDockerKeysUsedByTUI(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("TOMCAT_ENCRYPTION", "")
	t.Setenv("HORASPHERE_CONFIG_KEY", "")
	root := createTestHorasphereCheckout(t)
	d := &fakeKeyDocker{}
	a := &App{Docker: d}
	key, err := a.endpointKeyForTUI(root)
	if err != nil || key != "@@@@@@@@@@@@@@@@" {
		t.Fatalf("unexpected key or error: %q, %v", key, err)
	}
	if err := a.SaveCryptoKeys("CCCCCCCCCCCCCCCC", "AAAAAAAAAAAAAAAA"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(d.sql, "`s42-tools`.crypto_keys") {
		t.Fatal("keys must be saved in the s42-tools database")
	}
	for _, call := range d.calls {
		if strings.Contains(call, "CCCCCCCCCCCCCCCC") || strings.Contains(call, "AAAAAAAAAAAAAAAA") {
			t.Fatal("keys must not appear in Docker process arguments")
		}
	}
}

func TestDockerKeySaveRejectsInvalidKeys(t *testing.T) {
	d := &fakeKeyDocker{}
	if err := (&App{Docker: d}).SaveCryptoKeys("short", "AAAAAAAAAAAAAAAA"); err == nil {
		t.Fatal("invalid key must be rejected")
	}
	if len(d.calls) != 0 {
		t.Fatal("invalid keys must not start Docker")
	}
}

func TestViewCryptoKeysUsesEffectiveSources(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("TOMCAT_ENCRYPTION", "EEEEEEEEEEEEEEEE")
	t.Setenv("HORASPHERE_CONFIG_KEY", "")
	a := &App{Docker: &fakeKeyDocker{}}
	var out bytes.Buffer
	if err := a.ViewCryptoKeys(&out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "EEEEEEEEEEEEEEEE") || !strings.Contains(out.String(), "AAAAAAAAAAAAAAAA") {
		t.Fatal("expected environment override and stored configuration key")
	}
	if err := os.WriteFile("responses.txt", []byte("HORASPHERE_CONFIG_KEY=FFFFFFFFFFFFFFFF\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := a.ViewCryptoKeys(&out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "EEEEEEEEEEEEEEEE") || !strings.Contains(out.String(), "FFFFFFFFFFFFFFFF") {
		t.Fatal("expected environment override and response file key")
	}
}

type isolatedKeyDocker struct {
	name   string
	runner docker.CLI
}

func (d isolatedKeyDocker) Run(stdin string, args ...string) (string, string, error) {
	mapped := make([]string, len(args))
	for i, arg := range args {
		mapped[i] = strings.ReplaceAll(arg, cryptoContainer, d.name)
	}
	out, stderr, err := d.runner.Run(stdin, mapped...)
	return strings.ReplaceAll(out, d.name, cryptoContainer), stderr, err
}

func TestDockerKeyStoreIntegration(t *testing.T) {
	if os.Getenv("S42_CRYPTO_DOCKER_TEST") != "1" {
		t.Skip("set S42_CRYPTO_DOCKER_TEST=1 to run the Docker integration test")
	}
	d := isolatedKeyDocker{name: fmt.Sprintf("s42-tools-keys-test-%d", time.Now().UnixNano())}
	t.Cleanup(func() {
		if _, stderr, err := d.runner.Run("", "rm", "-f", d.name); err != nil {
			t.Errorf("remove test container: %v: %s", err, stderr)
		}
		if _, stderr, err := d.runner.Run("", "volume", "rm", d.name); err != nil {
			t.Errorf("remove test volume: %v: %s", err, stderr)
		}
	})
	t.Chdir(t.TempDir())
	t.Setenv("TOMCAT_ENCRYPTION", "")
	t.Setenv("HORASPHERE_CONFIG_KEY", "")
	root := createTestHorasphereCheckout(t)
	a := &App{Docker: d}
	if err := a.SaveCryptoKeys("CCCCCCCCCCCCCCCC", "AAAAAAAAAAAAAAAA"); err != nil {
		t.Fatal(err)
	}
	key, err := a.endpointKeyForTUI(root)
	if err != nil || key != "@@@@@@@@@@@@@@@@" {
		t.Fatalf("unexpected derived key or error: %q, %v", key, err)
	}
	var encrypted bytes.Buffer
	if err := cryptString("encrypt", key, " spaced secret ", &encrypted, false); err != nil {
		t.Fatal(err)
	}
	var decrypted bytes.Buffer
	if err := cryptString("decrypt", key, strings.TrimSuffix(encrypted.String(), "\n"), &decrypted, false); err != nil {
		t.Fatal(err)
	}
	if decrypted.String() != " spaced secret \n" {
		t.Fatal("stored keys did not produce a successful encryption/decryption round trip")
	}
	if err := a.SaveCryptoKeys("AAAAAAAAAAAAAAAA", "AAAAAAAAAAAAAAAA"); err != nil {
		t.Fatal(err)
	}
	key, err = a.endpointKeyForTUI(root)
	if err != nil || key != "BBBBBBBBBBBBBBBB" {
		t.Fatalf("replacement keys not used: %q, %v", key, err)
	}
}
