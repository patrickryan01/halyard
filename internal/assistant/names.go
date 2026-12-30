// Package assistant is the panel inside Halyard that does work for the person by calling Halyard's own MCP tools: search, read, draft,
// send, file, label, snooze, rules, calendar and contacts. It has no tools of its own. It runs against whatever model the person chose,
// with a key or server address they gave it, and it shows every action it takes.
package assistant

// Provider is somewhere a model can come from.
type Provider struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Wire    string `json:"-"`       // anthropic, or openai for every OpenAI compatible server
	BaseURL string `json:"baseURL"` // empty means the person types it
	NeedKey bool   `json:"needKey"`
	KeyHelp string `json:"keyHelp"` // where a person gets a key
	KeyURL  string `json:"keyURL"`
	Note    string `json:"note"`
}

// Providers is the list the settings page offers, in order. This and ui/web/assistant.js hold every name the person reads, so the wording
// is changed in these two files only.
var Providers = []Provider{
	{ID: "anthropic", Name: "Claude", Wire: "anthropic", BaseURL: "https://api.anthropic.com", NeedKey: true,
		KeyHelp: "an API key from the Claude Console", KeyURL: "https://platform.claude.com/",
		Note: "Anthropic's terms do not let other apps sign in with a Claude subscription, so this uses an API key. Usage is billed to that key."},
	{ID: "openai", Name: "OpenAI", Wire: "openai", BaseURL: "https://api.openai.com/v1", NeedKey: true,
		KeyHelp: "an API key from the OpenAI platform", KeyURL: "https://platform.openai.com/api-keys",
		Note: "This uses an API key. Usage is billed to that key."},
	{ID: "gemini", Name: "Gemini", Wire: "openai", BaseURL: "https://generativelanguage.googleapis.com/v1beta/openai", NeedKey: true,
		KeyHelp: "an API key from Google AI Studio", KeyURL: "https://aistudio.google.com/apikey",
		Note: "Google does not support signing in to other apps with a Google AI subscription, so this uses an API key."},
	{ID: "grok", Name: "Grok", Wire: "openai", BaseURL: "https://api.x.ai/v1", NeedKey: true,
		KeyHelp: "an API key from the xAI console", KeyURL: "https://console.x.ai/",
		Note: "This uses an API key from the xAI console. A SuperGrok or X subscription is billed separately and does not include one."},
	{ID: "local", Name: "A model on this computer", Wire: "openai", BaseURL: "http://127.0.0.1:11434/v1", NeedKey: false,
		Note: "Works with Ollama, LM Studio, llama.cpp and anything else that speaks the OpenAI chat format. Your mail never leaves this computer."},
	{ID: "server", Name: "A server you run, or your company runs", Wire: "openai", BaseURL: "", NeedKey: false,
		Note: "Any server that speaks the OpenAI chat format. Add its key if it asks for one."},
}

// ProviderByID finds one.
func ProviderByID(id string) (Provider, bool) {
	for _, p := range Providers {
		if p.ID == id {
			return p, true
		}
	}
	return Provider{}, false
}
