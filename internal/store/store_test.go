package store

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

type fakeDocker struct {
	stdout, stderr string
	err            error
	gotStdin       string
	gotArgs        []string
}

func (f *fakeDocker) Run(stdin string, args ...string) (string, string, error) {
	f.gotStdin, f.gotArgs = stdin, args
	return f.stdout, f.stderr, f.err
}

func TestParseBatchHandlesNullsAndEscapes(t *testing.T) {
	rows := parseBatch("id\tname\tnote\n1\tNULL\ta\\tb\\nc\\\\d\n2\tx\t\n")
	want := []Row{{"id": "1", "note": "a\tb\nc\\d"}, {"id": "2", "name": "x", "note": ""}}
	if !reflect.DeepEqual(rows, want) {
		t.Fatalf("got %#v, want %#v", rows, want)
	}
	if parseBatch("") != nil {
		t.Fatal("empty output must yield no rows")
	}
}

func TestLitEscapesQuotesAndBackslashes(t *testing.T) {
	if got := Lit(`a'b\c`); got != `'a''b\\c'` {
		t.Fatalf("got %s", got)
	}
}

func TestQueryUsesReadOnlyClientAndReportsFailures(t *testing.T) {
	d := &fakeDocker{stdout: "id\n1\n"}
	m := MySQL{Docker: d, Container: "db", Database: "app"}
	rows, err := m.Query("SELECT 1")
	if err != nil || len(rows) != 1 || d.gotStdin != "SELECT 1" {
		t.Fatalf("rows=%v err=%v stdin=%q", rows, err, d.gotStdin)
	}
	joined := strings.Join(d.gotArgs, " ")
	if !strings.Contains(joined, "READ ONLY") || d.gotArgs[len(d.gotArgs)-1] != "app" {
		t.Fatalf("unexpected docker args: %s", joined)
	}

	d.err, d.stderr = errors.New("exit status 1"), "mysql: [Warning] Using a password on the command line\nERROR 1146: no table"
	_, err = m.Query("SELECT 1")
	if err == nil || !strings.Contains(err.Error(), "ERROR 1146") || strings.Contains(err.Error(), "Using a password") {
		t.Fatalf("unexpected error: %v", err)
	}
}

type emptyStore struct{}

func (emptyStore) Query(string) ([]Row, error) { return nil, nil }

func TestLoadersReturnErrNotFound(t *testing.T) {
	r := Repository{Store: emptyStore{}}
	if _, _, err := r.LoadCompany("c"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("company: %v", err)
	}
	if _, err := r.LoadDriver("d"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("driver: %v", err)
	}
	if _, err := r.LoadVehicle("v"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("vehicle: %v", err)
	}
}
