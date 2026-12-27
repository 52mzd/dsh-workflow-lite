// Package client lists desktop relay endpoints. A relay endpoint does not
// automatically support headless workflows or unattended management.
package client

type Client struct {
	ID, Name string
	Workflow bool
}

func All() []Client {
	return []Client{
		{ID: "codex", Name: "Codex", Workflow: true},
		{ID: "dsh", Name: "DSH", Workflow: true},
		{ID: "opencode", Name: "OpenCode"},
		{ID: "pi", Name: "Pi"},
	}
}

func Lookup(id string) Client {
	for _, c := range All() {
		if c.ID == id {
			return c
		}
	}
	return Client{}
}

func SupportsRelay(id string) bool { return Lookup(id).ID != "" }
