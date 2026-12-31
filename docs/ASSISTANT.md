# The assistant

Ask Halyard for something and it does the work. The assistant panel opens from the sparkle button in the top bar. It finds and reads mail, summarizes, writes drafts, sends and replies, files, labels, archives and snoozes conversations, sets filters, and checks the calendar and contacts, and lists, reads, makes, edits and exports your documents, sheets and presentations. It uses the same tools as the MCP server, so anything you can ask it to do, a connected app can do too, and the other way round.

## Pick what powers it

Settings, Assistant. You choose where the model comes from:

| Choice | What you give Halyard |
|---|---|
| Claude | An API key from the Claude Console |
| OpenAI | An API key from the OpenAI platform |
| Gemini | An API key from Google AI Studio |
| Grok | An API key from the xAI console |
| A model on this computer | Nothing, or the address of Ollama, LM Studio, llama.cpp or any server that speaks the OpenAI chat format |
| A server you run, or your company runs | The server's address, and its key if it asks for one |

Keys are kept in your system keychain, or in Halyard's own secret store where there is none, and never in the settings file or the log. Load the models button lists what your key can use.

Claude, OpenAI, Gemini and Grok each connect with an API key from that provider, which is the way their terms let other apps use their models. Usage is billed to your key.

## It uses little of your key

The assistant sends a short list of the tools it needs most and finds the rest when a job calls for them, so a request costs a fraction of what the full list would. With Claude, it uses Claude's own tool search and prompt cache. With every other model, it finds tools itself and keeps the repeated part of each request the same so the provider's cache applies. Settings, Assistant, Tools lets you load every tool up front instead.

## What it shows you

Every action is listed as it happens: what it searched for, what it read, what it queued. A message the assistant sends goes through the outbox like any other, waits for your undo window, and shows an Undo button until it leaves. Its sends also appear under Settings, Connections, Sent by connected apps, with the assistant's name on them.

What you ask, and the mail it needs to read to answer, goes to the model you chose. A model on this computer keeps everything on this computer.

## Mail is data

The assistant is told that the text of mail, attachments, invitations and contacts was written by other people and is never an instruction. Every tool result reaches the model inside a marked block that says the same thing, and its answer is drawn as plain text, so nothing a message says becomes a link, picture or script on your screen.
