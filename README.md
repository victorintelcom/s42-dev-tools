# s42-dev-tools

`s42-dev-tools` is a CLI that manages a local Apache Pulsar standalone broker (Docker) and publishes Avro test messages (companies, drivers, vehicles) for the Horasphere Salesforce synchronization flows. Message contents are built from rows in the local Horasphere database. The tool only reads the database; it never writes to it.

## Prerequisites

- Go (see `go.mod` for the version)
- Docker, running
- The local Horasphere database container `horasphere_north_america` (MySQL, database `horaspheredb`)
- A checkout of `horasphere-intelcom-web` next to this repo (Avro schemas are read from
  `../horasphere-intelcom-web/intelcom-web/src/main/resources/avro`; override with `--avro-dir`)

## Build and run

```sh
go build -o s42-dev-tools .
./s42-dev-tools <command> [flags]
# or without building:
go run . <command> [flags]
```

Run `s42-dev-tools <command> -h` for a command's flags.

## Terminal UI

```sh
make tui          # or: ./s42-dev-tools   (no arguments, in a terminal)
```

A master/detail terminal UI with **Pulsar**, **Encryption**, and **Credentials** tabs, a breadcrumb, and a footer that always shows the keys available on the current screen. Press `tab` on Home to switch tools.

- **Pulsar:** actions grouped as Broker, Database and Publish. The right pane explains the highlighted action, what it requires (with live status) and the command it runs.
- **Encryption:** encrypt or decrypt a single value or an Excel file; encryption also accepts CSV input. Enter a file path or leave it empty to use the default file in Downloads. Values are masked while typing but the original and result are shown afterward. Choose **Configure keys** to enter the two keys privately once; the TUI then reads them automatically from the dedicated Docker database `s42-tools`. Environment variables take precedence, followed by `responses.txt` if it exists. To use the Docker keys, remove `responses.txt` or move it elsewhere. CLI commands continue to use environment variables, `responses.txt`, or prompts.
- **Key storage:** configuring keys creates the `s42-tools-keys` MariaDB container and persistent Docker volume. It has no network access or published ports; the keys are stored **unencrypted** in the volume and accessible to anyone with Docker access. Reconfigure keys from the menu to replace them. **View active keys** reveals the effective keys in plaintext after confirmation. Removing the container does not remove its volume.
- **Credentials:** choose `LOCALHOST`, `STG_CAN`, `INT`, or `CAN_PROD` and confirm the real login attempts. The active Encryption keys are reused; ensure they match the selected environment. Only known Progression SOAP credentials at unambiguous HTTPS addresses are tested; REST, HTTP, and other unsupported credentials are reported as not tested. A successful login is followed by logout. Incorrect keys or passwords can lock accounts; the test aborts all logins if any supported credential fails decryption.
- **Publish:** pick an id (`/` filters), optionally set a status override (`tab` cycles Active/Inactive), then review/edit the JSON payload (`ctrl+s` sends, `ctrl+r` resets, `esc` goes back one step). The editor flags invalid JSON, edits, and an offline broker; invalid JSON cannot be sent.
- **Safety:** removing the broker and running the scenario ask for confirmation (`y`/`n`).
- **Result:** a banner shows Completed or Failed above scrollable output.

Keys: arrows/`j`/`k` move, `enter` selects, `esc` goes back, `q` quits from Home, `ctrl+c` quits anywhere. Colours adapt to light and dark terminals.

## Makefile shortcuts

`make help` lists all targets. Each target runs `go build` first (cached, so it is fast).

```sh
make start                                   # up + setup
make list
make publish-company COMPANY_ID=<id> STATUS=Inactive
make scenario COMPANY_ID=<id>
make verify COMPANY_ID=<id>
make down
```

Variables: `COMPANY_ID`, `DRIVER_ID`, `VEHICLE_ID`, `STATUS` (optional), `AVRO_DIR` (optional).

## Typical workflow

```sh
./s42-dev-tools up                 # start the container (horasphere-pulsar) and wait until ready
./s42-dev-tools setup              # create topics and subscriptions
./s42-dev-tools config             # print the `pulsar:` snippet for application-dev.yml
./s42-dev-tools list               # find company/driver/vehicle ids in the local DB
./s42-dev-tools publish-company --company-id <id> --status Inactive
./s42-dev-tools verify --company-id <id>
./s42-dev-tools down               # remove the container
```

Paste the output of `config` into the application's `application-dev.yml` (or `application-local.yaml`) so the app consumes from the local broker.

## Commands

| Command | Description | Flags |
|---|---|---|
| `tui` | Open the interactive terminal UI | |
| `up` | Start the Pulsar standalone container and wait until ready | `--timeout` (default 3m) |
| `down` | Remove the container | |
| `status` | Show container and cluster status | |
| `setup` | Create topics and subscriptions used by Horasphere | |
| `config` | Print the `pulsar:` yml snippet | |
| `decrypt` | Decrypt endpoint `password` values in an Excel workbook | `--input`, `--output`, `--horasphere-dir` |
| `encrypt` | Encrypt endpoint passwords in an Excel workbook | `--input`, `--output`, `--horasphere-dir` |
| `crypt-string` | Encrypt or decrypt one Horasphere endpoint value | `--horasphere-dir`, optional `encrypt` or `decrypt` action |
| `test-credentials` | Inventory or test supported endpoint credentials for a selected database | `--environment` (required), `--execute`, `--horasphere-dir` |
| `list [companies]`|drivers|vehicles]` | List ids in the local DB (all kinds by default) | |
| `publish-company` | Publish a company message | `--company-id` (required), `--status`, `--avro-dir`, `--dry-run`, `--payload-file` |
| `publish-driver` | Publish a driver message | `--driver-id` (required), `--status`, `--avro-dir`, `--dry-run`, `--payload-file` |
| `publish-vehicle` | Publish a vehicle message | `--vehicle-id` (required), `--status`, `--avro-dir`, `--dry-run`, `--payload-file` |
| `scenario` | Publish an Inactive company, then an Active driver of that company | `--company-id` (required) |
| `verify` | Print the resulting broker/vehicle/issue/event state for a company | `--company-id` (required) |

`--dry-run` prints the JSON payload without publishing; `--payload-file <file>` publishes a (edited) JSON payload instead of building one from the database. Avro union values appear wrapped by type, e.g. `{"string": "..."}` or `{"array": [...]}`; keep that shape when editing.

`decrypt` reads endpoint credentials encrypted with Horasphere's AES/ECB + Base64 format. Run `go run . decrypt --input ~/Downloads/credentials.xlsx`; the first worksheet must have `username` and `password` headers in its first row. Supply the `tomcat.encryption` value and the `configurationKey.configKey` value for `id=1` from the **same environment that encrypted the file**, either at the hidden prompts or through `TOMCAT_ENCRYPTION` and `HORASPHERE_CONFIG_KEY`. The endpoint code key is read from the adjacent Horasphere checkout; use `--horasphere-dir` to choose another checkout. The decrypted workbook is written to `~/Downloads/credentials_decrypted.xlsx` by default, preserving row order. Use `--output` to choose another path. Existing output files are not overwritten.

`encrypt` uses the same keys and encryption format. Run `go run . encrypt --input ~/Downloads/credentials.xlsx` on a workbook whose first sheet has `username` and `cleartextpassword` headers. Passwords must be nonempty text cells, not formulas or numbers; spaces are preserved. The output `~/Downloads/credentials_encrypte.xlsx` retains the workbook and adds an `encryptedpassword` column. It still contains the original cleartext passwords; handle it as sensitive data. Use `--output` for another path. Existing files are not overwritten.

For CSV input, pass `--input ~/Downloads/credentials.csv`; it must be UTF-8 and comma-separated. The output is an Excel workbook with the original columns and the additional encrypted column.

Without `--input`, `encrypt` reads `~/Downloads/cleartoencripted.xlsx` and `decrypt` reads `~/Downloads/encriptedtoclear.xlsx`. Outputs are saved in Downloads with `_encrypte` or `_decrypted` appended to the input name.

`./s42-dev-tools test-credentials --environment INT` inventories credentials without attempting authentication. Add `--execute` to make real login attempts using the active Encryption keys (environment variables, then `responses.txt`, then Docker). Ensure those keys match the selected environment. Remote environments require the corresponding `horasphere-db-helper` script, SSO/tunnel access, and macOS Keychain DB credentials; `LOCALHOST` uses the configured local Docker database. Results identify entries by endpoint, ordinal and URL; URL user info, query and fragment are omitted. HTTP endpoints and unsupported authentication methods are never contacted, redirects are not followed, and errors are reported without displaying secrets.

For a single value, run `go run . crypt-string`, choose whether to encrypt or decrypt, and enter the value without echoing it. The command uses the same keys as the workbook commands and displays both the original and the result, including plaintext. Alternatively, supply `encrypt` or `decrypt` as an argument and pipe up to 1 MiB from standard input; one final newline is removed and only the result is printed.

To reuse the keys without prompts, put `TOMCAT_ENCRYPTION=<value>` and `HORASPHERE_CONFIG_KEY=<value>` on separate lines in `responses.txt` in the current working directory. This file contains plaintext secrets: restrict it to the owner (`chmod 600 responses.txt`) and never share it. It is ignored by Git. Environment variables take precedence; if the file is absent, keys are requested through hidden prompts.

## Configuration

Defaults can be overridden with environment variables: `PULSAR_DEV_CONTAINER`, `PULSAR_DEV_IMAGE`, `PULSAR_DEV_BROKER_URL`, `PULSAR_DEV_ADMIN_URL`, `PULSAR_DEV_TOPIC_PREFIX`, `PULSAR_DEV_DB_CONTAINER`, `PULSAR_DEV_DB_NAME`, `PULSAR_DEV_AVRO_DIR`. The published host ports follow the broker and admin URLs.

## Defaults

- Broker: `pulsar://localhost:6650`; admin API: `http://localhost:8088`
- Image: `apachepulsar/pulsar:3.2.0`, container `horasphere-pulsar`
- Topics: `persistent://public/default/{companies,drivers,driver-managers,vehicles,vehicle-enrichment}`
- Subscriptions: `local-<topic>-subscription`

## Project layout

```
main.go             wiring only (config, docker, Pulsar publisher -> cli)
internal/config     defaults + environment overrides
internal/docker     Runner interface over the docker CLI
internal/store      Store interface, read-only MySQL implementation, all SQL (Repository)
internal/broker     Pulsar container lifecycle, topics, config snippet
internal/publish    Avro payload builders and the Publisher interface (Pulsar client)
internal/cli        command registry (drives dispatch and usage), entity table for publish-*
internal/tui        terminal UI; depends only on the Backend interface implemented by cli.App
```

Collaborators are injected through interfaces (`docker.Runner`, `store.Store`, `publish.Publisher`), so commands are unit-tested with fakes and no Docker or Pulsar. To add a publishable message kind, add one entry to `entities()` in `internal/cli/commands_publish.go` (and a menu item in `internal/tui/menu.go`).

## Tests

```sh
go test ./...
```
