package cli

import (
	"flag"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	"pulsar-dev-tool/internal/store"
)

const listLimit = 50

func printRows(out io.Writer, title string, rows []store.Row, cols ...string) {
	fmt.Fprintf(out, "\n%s (%d)\n", title, len(rows))
	if len(rows) == 0 {
		return
	}
	table := make([][]string, 0, len(rows)+1)
	header := make([]string, len(cols))
	widths := make([]int, len(cols))
	for i, c := range cols {
		header[i] = strings.ToUpper(strings.ReplaceAll(strings.TrimPrefix(c, "idcrm_"), "_", " "))
		widths[i] = utf8.RuneCountInString(header[i])
	}
	table = append(table, header)
	for _, r := range rows {
		vals := make([]string, len(cols))
		for i, c := range cols {
			vals[i] = strings.ReplaceAll(r[c], "\n", `\n`)
			if strings.HasSuffix(c, "name") {
				vals[i] = truncate(vals[i], maxCell)
			}
			widths[i] = max(widths[i], utf8.RuneCountInString(vals[i]))
		}
		table = append(table, vals)
	}
	for n, vals := range table {
		var b strings.Builder
		b.WriteString("  ")
		for i, v := range vals {
			b.WriteString(v)
			if i < len(vals)-1 {
				b.WriteString(strings.Repeat(" ", widths[i]-utf8.RuneCountInString(v)+3))
			}
		}
		fmt.Fprintln(out, b.String())
		if n == 0 {
			fmt.Fprintln(out, "  "+strings.Repeat("─", sum(widths)+3*(len(widths)-1)))
		}
	}
}

const maxCell = 28

// truncate shortens long values (names) so wide tables still fit a terminal.
func truncate(v string, n int) string {
	r := []rune(v)
	if len(r) <= n {
		return v
	}
	return string(r[:n-1]) + "…"
}

func sum(xs []int) (t int) {
	for _, x := range xs {
		t += x
	}
	return t
}

// cmdList prints ids and statuses only (no personal data) so they can be used with the publish commands.
// An optional argument (companies, drivers, vehicles) limits the output to one kind.
func cmdList(a *App, args []string, out io.Writer) error {
	kind := ""
	if len(args) > 0 {
		kind = args[0]
	}
	shown := 0
	for _, e := range entities() {
		if kind != "" && e.topicKey != kind {
			continue
		}
		shown++
		for _, s := range e.sections {
			rows, err := s.query(a.Repo, listLimit)
			if err != nil {
				return err
			}
			printRows(out, s.title, rows, s.cols...)
		}
	}
	if shown == 0 {
		return fmt.Errorf("unknown kind %q (use companies, drivers or vehicles)", kind)
	}
	return nil
}

// companyIDFlag parses the --company-id flag shared by scenario and verify.
func companyIDFlag(name string, args []string, out io.Writer, help string) (id string, done bool, err error) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	company := fs.String("company-id", "", help)
	if done, err := parseFlags(fs, args, out); done {
		return "", true, err
	}
	if *company == "" {
		return "", true, fmt.Errorf("--company-id is required")
	}
	return *company, false, nil
}

func cmdVerify(a *App, args []string, out io.Writer) error {
	company, done, err := companyIDFlag("verify", args, out, "Salesforce company id (required)")
	if done {
		return err
	}
	sections, err := a.Repo.Verify(company)
	if err != nil {
		return err
	}
	for _, s := range sections {
		printRows(out, s.Title, s.Rows, s.Cols...)
	}
	return nil
}

func cmdScenario(a *App, args []string, out io.Writer) error {
	company, done, err := companyIDFlag("scenario", args, out, "Salesforce company id from the database (required)")
	if done {
		return err
	}
	if err := a.buildAndSend("company", company, "Inactive", out); err != nil {
		return err
	}
	driverID, err := a.Repo.DriverIDForCompany(company)
	if err != nil {
		return err
	}
	if driverID == "" {
		fmt.Fprintln(out, "no driver found for the company; only the company message was published")
		return nil
	}
	// an Active driver event that must not reactivate the deactivated broker
	if err := a.buildAndSend("driver", driverID, "Active", out); err != nil {
		return err
	}
	fmt.Fprintf(out, "published; once the app has processed the events run: pulsar-dev-tool verify --company-id %s\n", company)
	return nil
}
