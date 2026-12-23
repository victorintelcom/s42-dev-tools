package tui

// requirement is a precondition shown (with its live state when known) in the detail pane.
type requirement int

const (
	needBroker requirement = iota
	needDatabase
)

type menuItem struct {
	icon               string
	group, title, desc string
	does               []string   // what the action does, shown in the detail pane
	steps              [][]string // commands run in order when no id is needed
	pick               string     // "company", "driver" or "vehicle": choose an id first
	publish            bool       // review/edit the payload and publish it instead of running cmd
	cmd, flag          string     // command and id flag run with the picked id when publish is false
	confirm            string     // when set, ask for confirmation with this text before running
	needs              []requirement
	cryptAction        string
	cryptFile          bool
	cryptKeys          bool
	viewKeys           bool
	testCredentials    bool
}

// menuKind is a database entity that gets a "list" and a "publish" entry; add a kind here to expose it.
type menuKind struct{ kind, plural, title, icon string }

var menuKinds = []menuKind{
	{"company", "companies", "Company", "🏢"},
	{"driver", "drivers", "Driver", "🧑"},
	{"vehicle", "vehicles", "Vehicle", "🚚"},
}

func (k menuKind) listItem() menuItem {
	return menuItem{group: "Database", icon: k.icon, title: "List " + k.plural, desc: "Ids and statuses of " + k.plural,
		does:  []string{"Lists ids and statuses only, no personal data"},
		steps: [][]string{{"list", k.plural}}, needs: []requirement{needDatabase}}
}

func (k menuKind) publishItem() menuItem {
	return menuItem{group: "Publish", icon: k.icon, title: k.title, desc: "Publish a " + k.kind + " message",
		does: []string{"Builds the message from the database row", "Optional status override", "Review and edit the JSON before sending"},
		pick: k.kind, publish: true, needs: []requirement{needBroker, needDatabase}}
}

var menuItems = buildMenu()

func itemsForTool(selected tool) []menuItem {
	var items []menuItem
	for _, item := range menuItems {
		if (item.group == "Crypto" && selected == toolCrypto) ||
			(item.group == "Credentials" && selected == toolCredentials) ||
			(item.group != "Crypto" && item.group != "Credentials" && selected == toolPulsar) {
			items = append(items, item)
		}
	}
	return items
}

func buildMenu() []menuItem {
	var items []menuItem
	for _, it := range staticItems {
		switch it.title {
		case "Verify company":
			for _, k := range menuKinds {
				items = append(items, k.listItem())
			}
		case "Scenario":
			for _, k := range menuKinds {
				items = append(items, k.publishItem())
			}
		}
		items = append(items, it)
	}
	return items
}

var staticItems = []menuItem{
	{group: "Broker", icon: "⚡", title: "Start broker", desc: "Start Pulsar and create the Horasphere topics",
		does:  []string{"Starts the Pulsar standalone container", "Waits until the broker is ready", "Creates topics and subscriptions"},
		steps: [][]string{{"up"}, {"setup"}}},
	{group: "Broker", icon: "🛑", title: "Stop broker", desc: "Remove the Pulsar container",
		does:  []string{"Removes the container and its messages"},
		steps: [][]string{{"down"}}, confirm: "Remove the Pulsar container? Unconsumed messages are lost."},
	{group: "Broker", icon: "🩺", title: "Status", desc: "Container and cluster status", steps: [][]string{{"status"}}},
	{group: "Broker", icon: "📋", title: "Config snippet", desc: "pulsar: yml for application-dev.yml",
		does:  []string{"Prints the pulsar: block pointing the app at this broker"},
		steps: [][]string{{"config"}}},

	{group: "Database", icon: "🔍", title: "Verify company", desc: "Broker, vehicle, issue and event state",
		does: []string{"Shows the state the app produced after processing the messages"},
		pick: "company", cmd: "verify", flag: "--company-id", needs: []requirement{needDatabase}},

	{group: "Publish", icon: "🎬", title: "Scenario", desc: "Inactive company, then Active driver",
		does: []string{"Publishes the company as Inactive", "Then publishes one of its drivers as Active", "Checks the driver event does not reactivate the broker"},
		pick: "company", cmd: "scenario", flag: "--company-id", confirm: "Publish an Inactive company and an Active driver?",
		needs: []requirement{needBroker, needDatabase}},

	{group: "Crypto", icon: "🔒", title: "Encrypt value", desc: "Encrypt a single Horasphere endpoint value",
		does: []string{"Enter a value privately", "Displays the original and the encrypted result"}, cryptAction: "encrypt"},
	{group: "Crypto", icon: "🔓", title: "Decrypt value", desc: "Decrypt a single Horasphere endpoint value",
		does: []string{"Enter a value privately", "Displays the encrypted value and plaintext"}, cryptAction: "decrypt"},
	{group: "Crypto", icon: "📄", title: "Encrypt file", desc: "Encrypt passwords in an Excel or CSV file",
		does: []string{"Accepts an input path or uses the default in Downloads", "Creates an Excel file containing the encrypted column and the original plaintext"}, cryptAction: "encrypt", cryptFile: true},
	{group: "Crypto", icon: "📄", title: "Decrypt file", desc: "Decrypt passwords in an Excel file",
		does: []string{"Accepts an input path or uses the default in Downloads", "Creates an Excel file containing plaintext passwords"}, cryptAction: "decrypt", cryptFile: true},
	{group: "Crypto", icon: "🔑", title: "Configure keys", desc: "Save encryption keys in the local Docker database",
		does: []string{"Enter both keys privately", "Stores them in a dedicated persistent Docker volume"}, cryptKeys: true},
	{group: "Crypto", icon: "👁", title: "View active keys", desc: "Display the encryption keys currently in use",
		does: []string{"Shows the effective keys in plaintext after confirmation"}, viewKeys: true,
		confirm: "Display the active keys in plaintext on this screen?"},
	{group: "Credentials", icon: "🔎", title: "Test credentials", desc: "Check supported endpoint logins",
		does: []string{"Choose a database; use the active Encryption keys", "Only supported HTTPS SOAP logins are tested", "Other credentials are reported as not tested"}, testCredentials: true},
}

type pickItem struct{ id, desc string }

func (p pickItem) Title() string       { return p.id }
func (p pickItem) Description() string { return p.desc }
func (p pickItem) FilterValue() string { return p.id + " " + p.desc }
