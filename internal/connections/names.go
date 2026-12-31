package connections

// This is the one place that names the programs a person can connect. A word here is what the Connections page and the setup text
// say, so changing how Halyard talks about them is a change to this file and nothing else.

// Program is something a person connects to Halyard.
type Program struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Mode  string `json:"mode"`  // "oneclick" writes the program's own settings after a click; "copy" gives text to paste
	Where string `json:"where"` // a short line on where the connection ends up
	Note  string `json:"note"`  // a short line on what to expect
}

// Programs lists them in the order the page shows them.
var Programs = []Program{
	{ID: "claude-desktop", Name: "Claude Desktop", Mode: "oneclick", Where: "Its settings file, claude_desktop_config.json", Note: "Quit and reopen Claude Desktop once, then Halyard shows in its connectors."},
	{ID: "claude-code", Name: "Claude Code", Mode: "oneclick", Where: "Claude Code's own list, through its claude command", Note: "Run /mcp in Claude Code to see Halyard connected."},
	{ID: "grok-build", Name: "Grok Build", Mode: "oneclick", Where: "~/.grok/config.toml", Note: "Start a new Grok Build session and Halyard is in its server list."},
	{ID: "chatgpt", Name: "ChatGPT", Mode: "copy", Where: "OpenAI's Secure MCP Tunnel, which runs on this computer", Note: "ChatGPT cannot reach a program on your computer by itself. The tunnel dials out to OpenAI, so nothing opens to the internet."},
	{ID: "other", Name: "Another app", Mode: "copy", Where: "Whatever that app uses for MCP servers", Note: "Any app that speaks MCP can use the address and key, or the command."},
}

// Program finds one by id.
func ProgramByID(id string) (Program, bool) {
	for _, p := range Programs {
		if p.ID == id {
			return p, true
		}
	}
	return Program{}, false
}

// ServerName is the name a program lists Halyard under.
const ServerName = "halyard"
