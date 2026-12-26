// Package plugin is the one interface every mail provider implements. The
// sync engine and the UI know nothing about Gmail, Graph, IMAP or JMAP; they
// only see a Provider.
package plugin

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/patrickryan01/halyard/internal/mailtypes"
)

// Profile is who the provider says the signed in person is.
type Profile struct {
	Email string
	Name  string
}

// SyncResult is one incremental pass. State is opaque to the engine: Gmail
// stores a history ID, Graph a delta link per folder, IMAP UIDVALIDITY and
// UIDNEXT, JMAP the Email state string.
type SyncResult struct {
	Change mailtypes.Change
	State  string
	// Full is true when the pass was a full resync, so the engine replaces
	// what it holds instead of merging.
	Full bool
	// Backfilled is true when this pass loaded history page by page through Emit: its mail is not new arrivals, so
	// the engine raises no notifications and runs no rules for it.
	Backfilled bool
}

// Progress says how far a first sync or a backfill has got, for the sync indicator.
type Progress struct {
	Folder        string `json:"folder,omitempty"` // the folder or label being loaded now
	FoldersDone   int    `json:"foldersDone"`
	FoldersTotal  int    `json:"foldersTotal"`
	Messages      int    `json:"messages"`      // messages in the cache for this account so far
	MessagesTotal int    `json:"messagesTotal"` // what the server says it holds; 0 while unknown
	// Note says why the pass is waiting while it waits: "slow" when the server asked Halyard to slow down, "silent" when it did
	// not answer, with NoteSecs the seconds until the next try. Empty while pages are arriving.
	Note     string `json:"note,omitempty"`
	NoteSecs int    `json:"noteSecs,omitempty"`
}

// Batch is one page of a sync handed to the engine while the pass is still running, so mail shows up as it arrives
// instead of after the last folder.
type Batch struct {
	Change mailtypes.Change
	// Full replaces what the cache holds for the account before this batch is stored. Only the first batch of a full
	// resync sets it.
	Full bool
	// Checkpoint is the sync state to resume from if the app stops now. Empty keeps the state the account already has.
	Checkpoint string
	Progress   Progress
	// Backfill says this page is history being loaded, so the engine stores it now. A page without it is folded into the
	// final result, where the engine can tell new arrivals from old mail.
	Backfill bool
}

// Sink receives batches. The engine puts one in the context of every Sync; a provider never needs to know whether one is
// there.
type Sink interface {
	Flush(Batch) error
}

type sinkKey struct{}

// Noter is a Sink that also shows why a sync is waiting.
type Noter interface {
	Note(note string, secs int)
}

// Note tells the person why the sync is waiting (see Progress.Note). With no sink in the context it does nothing.
func Note(ctx context.Context, note string, secs int) {
	if n, ok := ctx.Value(sinkKey{}).(Noter); ok && n != nil {
		n.Note(note, secs)
	}
}

// WithSink returns a context whose Emit calls go to s.
func WithSink(ctx context.Context, s Sink) context.Context {
	return context.WithValue(ctx, sinkKey{}, s)
}

// Emit hands a batch to the engine so it is stored and shown now. With no sink in the context (a test calling Sync
// directly) the batch is folded into res, so a provider returns the same total either way.
func Emit(ctx context.Context, res *SyncResult, b Batch) error {
	if s, ok := ctx.Value(sinkKey{}).(Sink); ok && s != nil && b.Backfill {
		// whatever earlier pages folded into res goes out first, so a checkpoint never runs ahead of stored mail
		b.Change.Upsert = append(res.Change.Upsert, b.Change.Upsert...)
		b.Change.Delete = append(res.Change.Delete, b.Change.Delete...)
		b.Change.Flags = append(res.Change.Flags, b.Change.Flags...)
		res.Change.Upsert, res.Change.Delete, res.Change.Flags = nil, nil, nil
		b.Full = b.Full || res.Full
		res.Full = false
		res.Backfilled = true
		return s.Flush(b)
	}
	res.Change.Upsert = append(res.Change.Upsert, b.Change.Upsert...)
	res.Change.Delete = append(res.Change.Delete, b.Change.Delete...)
	res.Change.Flags = append(res.Change.Flags, b.Change.Flags...)
	if len(b.Change.Folders) > 0 {
		res.Change.Folders = b.Change.Folders
	}
	res.Full = res.Full || b.Full
	return nil
}

// Streaming says whether a sink is listening, for providers that choose a page size by it.
func Streaming(ctx context.Context) bool {
	s, ok := ctx.Value(sinkKey{}).(Sink)
	return ok && s != nil
}

// BackfillPrefix marks a sync state that carries an unfinished backfill next to the plain state it will resume from.
const BackfillPrefix = "halyard-backfill:"

// WrapBackfill builds a resumable state: inner is the provider's normal state, cursor says where the backfill stopped.
func WrapBackfill(inner string, cursor any) string {
	b, _ := json.Marshal(struct {
		S string `json:"s"`
		B any    `json:"b"`
	}{inner, cursor})
	return BackfillPrefix + string(b)
}

// UnwrapBackfill splits a resumable state. ok is false for a plain state, which is returned as inner.
func UnwrapBackfill(state string, cursor any) (inner string, ok bool) {
	if !strings.HasPrefix(state, BackfillPrefix) {
		return state, false
	}
	var w struct {
		S string          `json:"s"`
		B json.RawMessage `json:"b"`
	}
	if json.Unmarshal([]byte(strings.TrimPrefix(state, BackfillPrefix)), &w) != nil {
		return "", false
	}
	if json.Unmarshal(w.B, cursor) != nil {
		return w.S, false
	}
	return w.S, true
}

type Provider interface {
	Kind() string
	Profile(ctx context.Context) (Profile, error)
	// Sync fetches changes since state. An empty state means first sync.
	Sync(ctx context.Context, state string) (SyncResult, error)
	Send(ctx context.Context, m mailtypes.Outgoing) error
	Apply(ctx context.Context, a mailtypes.Action) error
	Attachment(ctx context.Context, remoteMsgID, attachmentID string) ([]byte, string, error)
	Contacts(ctx context.Context, query string) ([]mailtypes.Contact, error)
	// Watch blocks, calling notify whenever the server says something changed
	// (IMAP IDLE, JMAP EventSource, or a short poll where the API has no
	// stream). It returns when ctx ends or the connection fails.
	Watch(ctx context.Context, notify func()) error
	Close() error
}

// Factory builds a provider for one account. secret returns the stored secret
// blob for the account (token JSON or password) and save writes back a
// refreshed one.
type Factory func(acct mailtypes.Account, sec Secrets) (Provider, error)

type Secrets interface {
	Get() ([]byte, error)
	Put([]byte) error
}

var (
	mu       sync.RWMutex
	registry = map[string]Factory{}
)

func Register(kind string, f Factory) {
	mu.Lock()
	defer mu.Unlock()
	registry[kind] = f
}

func New(acct mailtypes.Account, sec Secrets) (Provider, error) {
	mu.RLock()
	f, ok := registry[acct.Kind]
	mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("no provider plugin for %q", acct.Kind)
	}
	return f(acct, sec)
}

func Kinds() []string {
	mu.RLock()
	defer mu.RUnlock()
	var k []string
	for n := range registry {
		k = append(k, n)
	}
	sort.Strings(k)
	return k
}

// FolderCreator is implemented by providers that can create a label or folder.
// It returns the new folder's remote ID.
type FolderCreator interface {
	CreateFolder(ctx context.Context, name string, role string) (string, error)
}

// ContactWriter is implemented by providers with an address book that takes
// writes. Contacts for other accounts are kept in the local address book.
type ContactWriter interface {
	CreateContact(ctx context.Context, c mailtypes.Contact) (mailtypes.Contact, error)
	UpdateContact(ctx context.Context, c mailtypes.Contact) (mailtypes.Contact, error)
	DeleteContact(ctx context.Context, id string) error
}

// DraftSaver is implemented by providers that keep drafts on the server, so a
// draft written here shows up in the provider's own Drafts folder everywhere.
type DraftSaver interface {
	// SaveDraft writes the draft, replacing replaceID when it is not empty, and
	// returns the ID to pass back next time.
	SaveDraft(ctx context.Context, o mailtypes.Outgoing, replaceID string) (string, error)
	DeleteDraft(ctx context.Context, id string) error
	// DraftID turns the remote ID of a message in the Drafts folder into the
	// ID SaveDraft and DeleteDraft use for it.
	DraftID(ctx context.Context, messageRemoteID string) (string, error)
}

// FolderManager is implemented by providers that can rename and delete a folder or label.
type FolderManager interface {
	RenameFolder(ctx context.Context, remoteID, name string) error
	DeleteFolder(ctx context.Context, remoteID string) error
}

// IdentityLister is implemented by providers that know the addresses a person may send as (Gmail send-as, JMAP
// identities, Microsoft aliases).
type IdentityLister interface {
	Identities(ctx context.Context) ([]mailtypes.Identity, error)
}

// VacationManager is implemented by providers that keep an automatic reply on the server, so it answers while this
// app is closed.
type VacationManager interface {
	GetVacation(ctx context.Context) (mailtypes.Vacation, error)
	SetVacation(ctx context.Context, v mailtypes.Vacation) error
}

// RawFetcher is implemented by providers that can return the original text of a message, exactly as it was sent. It is
// what signature checks, decryption, view source and a faithful export read.
type RawFetcher interface {
	Raw(ctx context.Context, remoteMsgID string) ([]byte, error)
}

// OrderFolders puts the folders a person opens first at the front, so the Inbox fills before the archive does.
func OrderFolders(fs []mailtypes.Folder) []mailtypes.Folder {
	rank := map[string]int{mailtypes.RoleInbox: 0, mailtypes.RoleDrafts: 1, mailtypes.RoleSent: 2, mailtypes.RoleStarred: 3, mailtypes.RoleCustom: 4,
		mailtypes.RoleArchive: 5, mailtypes.RoleAll: 6, mailtypes.RoleSpam: 7, mailtypes.RoleTrash: 8}
	out := append([]mailtypes.Folder(nil), fs...)
	sort.SliceStable(out, func(a, b int) bool { return rank[out[a].Role] < rank[out[b].Role] })
	return out
}
