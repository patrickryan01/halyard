package connections

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// BridgePath is the command a program runs to reach the app: halyardctl beside the running program, or the running program itself.
func BridgePath() string {
	exe, err := os.Executable()
	if err != nil {
		return "halyardctl"
	}
	name := "halyardctl"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if p := filepath.Join(filepath.Dir(exe), name); fileExists(p) {
		return p
	}
	return exe
}

func fileExists(p string) bool { _, err := os.Stat(p); return err == nil }

// env is what a launched bridge needs besides its key: the data folder, when it is not the default.
func env(key, dir string) map[string]string {
	e := map[string]string{"HALYARD_MCP_TOKEN": key}
	if os.Getenv("HALYARD_DATA") != "" {
		e["HALYARD_DATA"] = dir
	}
	return e
}

// backup copies a file before it is changed and returns the copy's path; a file that does not exist needs none.
func backup(path string) (string, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	bp := path + ".halyard-backup-" + time.Now().Format("20060102-150405")
	return bp, os.WriteFile(bp, b, 0o600)
}

// ClaudeDesktopPath is where Claude Desktop keeps its settings.
func ClaudeDesktopPath() string {
	if p := os.Getenv("HALYARD_CLAUDE_DESKTOP_CONFIG"); p != "" {
		return p
	}
	switch runtime.GOOS {
	case "windows":
		return filepath.Join(os.Getenv("APPDATA"), "Claude", "claude_desktop_config.json")
	case "darwin":
		h, _ := os.UserHomeDir()
		return filepath.Join(h, "Library", "Application Support", "Claude", "claude_desktop_config.json")
	}
	c, _ := os.UserConfigDir()
	return filepath.Join(c, "Claude", "claude_desktop_config.json")
}

// Result says what a one click connect did.
type Result struct {
	Path   string `json:"path"`
	Backup string `json:"backup,omitempty"`
	Note   string `json:"note"`
}

// writeAtomic replaces a file through a temporary one beside it, so a crash never leaves half a settings file.
func writeAtomic(path string, b []byte, perm os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".halyard-tmp"
	if err := os.WriteFile(tmp, b, perm); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// WriteClaudeDesktop adds Halyard to Claude Desktop's settings and keeps everything else in the file. A file that cannot be read as JSON is
// left alone and reported.
func WriteClaudeDesktop(key, dir string) (Result, error) {
	path := ClaudeDesktopPath()
	doc := map[string]any{}
	if b, err := os.ReadFile(path); err == nil && len(bytes.TrimSpace(b)) > 0 {
		dec := json.NewDecoder(bytes.NewReader(b))
		dec.UseNumber()
		if err := dec.Decode(&doc); err != nil {
			return Result{}, fmt.Errorf("%s is not valid JSON, so it was left alone: %v", path, err)
		}
	}
	bp, err := backup(path)
	if err != nil {
		return Result{}, err
	}
	servers, _ := doc["mcpServers"].(map[string]any)
	if servers == nil {
		servers = map[string]any{}
	}
	servers[ServerName] = map[string]any{"command": BridgePath(), "args": []string{"mcp-bridge"}, "env": env(key, dir)}
	doc["mcpServers"] = servers
	out, _ := json.MarshalIndent(doc, "", "  ")
	if err := writeAtomic(path, append(out, '\n'), 0o600); err != nil {
		return Result{}, err
	}
	return Result{Path: path, Backup: bp, Note: "Quit Claude Desktop and open it again."}, nil
}

// WriteClaudeCode adds Halyard through Claude Code's own claude command, at user scope, after copying its settings file.
func WriteClaudeCode(key, dir string) (Result, error) {
	bin, err := exec.LookPath("claude")
	if err != nil {
		return Result{}, errors.New("Claude Code is not installed on this computer (no claude command found)")
	}
	h, _ := os.UserHomeDir()
	cfg := filepath.Join(h, ".claude.json")
	bp, err := backup(cfg)
	if err != nil {
		return Result{}, err
	}
	_ = exec.Command(bin, "mcp", "remove", "--scope", "user", ServerName).Run() // replaces an earlier Halyard entry; none is fine
	args := []string{"mcp", "add", "--scope", "user", "--transport", "stdio"}
	for k, v := range env(key, dir) {
		args = append(args, "--env", k+"="+v)
	}
	args = append(args, ServerName, "--", BridgePath(), "mcp-bridge")
	if out, err := exec.Command(bin, args...).CombinedOutput(); err != nil {
		return Result{}, fmt.Errorf("claude mcp add failed: %s", strings.ReplaceAll(string(out), key, "***"))
	}
	return Result{Path: cfg, Backup: bp, Note: "Run /mcp in Claude Code to see Halyard connected."}, nil
}

// GrokPath is Grok Build's settings file.
func GrokPath() string {
	if p := os.Getenv("HALYARD_GROK_CONFIG"); p != "" {
		return p
	}
	h, _ := os.UserHomeDir()
	return filepath.Join(h, ".grok", "config.toml")
}

func tomlLit(s string) string { return "'" + strings.ReplaceAll(s, "'", "") + "'" }

// WriteGrok adds or replaces the [mcp_servers.halyard] table in Grok Build's config.toml and leaves every other line as it was.
func WriteGrok(key, dir string) (Result, error) {
	path := GrokPath()
	old, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return Result{}, err
	}
	bp, err := backup(path)
	if err != nil {
		return Result{}, err
	}
	var envs []string
	for k, v := range env(key, dir) {
		envs = append(envs, k+" = "+tomlLit(v))
	}
	block := "[mcp_servers." + ServerName + "]\ncommand = " + tomlLit(BridgePath()) + "\nargs = ['mcp-bridge']\nenv = { " + strings.Join(envs, ", ") + " }\n"
	var kept []string
	skip := false
	for _, l := range strings.SplitAfter(string(old), "\n") {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "[") {
			skip = t == "[mcp_servers."+ServerName+"]" || strings.HasPrefix(t, "[mcp_servers."+ServerName+".")
		}
		if !skip {
			kept = append(kept, l)
		}
	}
	text := strings.Join(kept, "")
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	if text != "" {
		text += "\n"
	}
	if err := writeAtomic(path, []byte(text+block), 0o600); err != nil {
		return Result{}, err
	}
	return Result{Path: path, Backup: bp, Note: "Start a new Grok Build session."}, nil
}

// Setup is what a person is shown when a program cannot be written for them: the key just made, the steps to take, and the few things they
// copy (a command, an address and key). Steps are plain sentences; only Code is for copying.
type Setup struct {
	Key   string `json:"key"`
	Steps []Step `json:"steps"`
	Code  []Code `json:"code"`
}

// Step is one plain instruction.
type Step struct {
	Text string `json:"text"`
	Link string `json:"link,omitempty"`
}

// Code is text to copy exactly, with the words that say where it goes.
type Code struct {
	Label string `json:"label"`
	Text  string `json:"text"`
}

// CopySetup returns the setup for a program that cannot be written for the person, for the key just made.
func CopySetup(program, key, url string) Setup {
	cfg, _ := json.MarshalIndent(map[string]any{"mcpServers": map[string]any{ServerName: map[string]any{
		"type": "http", "url": url, "headers": map[string]string{"Authorization": "Bearer " + key}}}}, "", "  ")
	cmd := bridgeCommand(key)
	if program == "chatgpt" {
		return Setup{Key: key,
			Steps: []Step{
				{Text: "In OpenAI's platform, make a tunnel and install its tunnel client on this computer. The client dials out to OpenAI, so nothing opens on your network.", Link: "https://developers.openai.com/api/docs/guides/secure-mcp-tunnels"},
				{Text: "Give the tunnel client the command below as its MCP server (the --mcp-command option), then start it."},
				{Text: "In ChatGPT, open Plugins, choose Add custom MCP server, choose Tunnel under Connection, and pick your tunnel."},
			},
			Code: []Code{{Label: "Command for the tunnel client", Text: cmd}}}
	}
	return Setup{Key: key,
		Steps: []Step{
			{Text: "In the app, add an MCP server. If it takes a web address, use the first block below. If it starts a program, use the command."},
			{Text: "The key is shown once. Copy it now if you need it somewhere else."},
		},
		Code: []Code{{Label: "Web address and key, as a client config", Text: string(cfg)}, {Label: "Command that starts the connection", Text: cmd}}}
}

func onPath(name string) bool { _, err := exec.LookPath(name); return err == nil }

// bridgeCommand is the one line that starts the bridge with a key, written for the shell the person has: cmd.exe on Windows, a POSIX
// shell elsewhere.
func bridgeCommand(key string) string {
	if runtime.GOOS == "windows" {
		return fmt.Sprintf(`cmd /c "set HALYARD_MCP_TOKEN=%s&& "%s" mcp-bridge"`, key, BridgePath())
	}
	return fmt.Sprintf("HALYARD_MCP_TOKEN=%s %s mcp-bridge", key, BridgePath())
}
