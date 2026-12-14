// Package store keeps the server's accounts, devices, pushed projects and
// sessions, shares, library and (later) knowledge chunks. Store is the
// interface the API talks to; Postgres is the implementation, and an
// in-memory one exists for tests and a quick start without a database.
package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/agentferry/agentferry/server/internal/proto"
)

// ErrNotFound is a row that is not there, or not this account's.
var ErrNotFound = errors.New("not found")

// ErrTaken is a username or device that is already used.
var ErrTaken = errors.New("already taken")

// KnowledgeChunk is one piece of a document ready for the knowledge base:
// its text, the hash that makes it unique in the account, and a vector when
// an embedding provider made one.
type KnowledgeChunk struct {
	Kind        string
	Name        string
	SourceAgent string
	SourceKey   string
	Text        string
	Hash        string
	Meta        json.RawMessage
	Embedding   []float32
	// EmbeddingModel is the model that made Embedding; "" when there is none.
	EmbeddingModel string
}

// IdempotentPush is one push answer that was kept, so a client that repeats
// the same request id gets it again instead of a second push.
type IdempotentPush struct {
	Fingerprint string
	Status      int
	Body        []byte
}

// Store is one account's data, reached by the API.
type Store interface {
	// Close gives back what the store holds.
	Close()

	// Accounts.
	CreateAccount(ctx context.Context, username, display, passwordHash string) (proto.Account, error)
	// AccountByUsername is the account and its password hash.
	AccountByUsername(ctx context.Context, username string) (proto.Account, string, error)
	// AccountByID is one account, whatever its state, for an administrator's
	// view. A row that is not there is ErrNotFound.
	AccountByID(ctx context.Context, id string) (proto.Account, error)
	// Accounts is every account on the server, for an administrator.
	Accounts(ctx context.Context) ([]proto.Account, error)
	SetAccountPassword(ctx context.Context, id, passwordHash string) error
	SetAccountAdmin(ctx context.Context, id string, admin bool) error
	SetAccountDisabled(ctx context.Context, id string, disabled bool) error
	// EnsureAdmin makes username the server's first administrator when it has
	// none. It reports whether it made one; with an administrator already
	// there it does nothing and reports false, so an environment variable
	// naming one stops having any effect after the first start.
	EnsureAdmin(ctx context.Context, username, display, passwordHash string) (bool, error)

	// Audit records an administrative action, and lists them.
	Audit(ctx context.Context, accountID, actorID, actorName, action, target, detail string) error
	AuditEvents(ctx context.Context, accountID string, limit int) ([]proto.AuditEvent, error)

	// Devices.
	CreateDevice(ctx context.Context, accountID, name, platform string, tokenHash []byte) (proto.Device, error)
	// DeviceByToken is the device the token hash names, and its account.
	DeviceByToken(ctx context.Context, tokenHash []byte) (proto.Device, proto.Account, error)
	TouchDevice(ctx context.Context, deviceID string) error
	Devices(ctx context.Context, accountID string) ([]proto.Device, error)
	RevokeDevice(ctx context.Context, accountID, deviceID string) error

	// What clients pushed.
	Push(ctx context.Context, accountID, deviceID string, p proto.Push) (proto.PushResult, error)
	// IdempotentPush is the answer kept for a request id, when this account
	// has already had one. found is false after the retention window.
	IdempotentPush(ctx context.Context, accountID, key string) (out IdempotentPush, found bool, err error)
	// SaveIdempotentPush keeps a push's answer under its request id. The
	// first answer for an id is the one that stays.
	SaveIdempotentPush(ctx context.Context, accountID, key string, out IdempotentPush) error
	// RecordPushFailures keeps the items a push carried that were not valid,
	// so a failure is visible after the client's answer is gone. It never
	// fails the push itself.
	RecordPushFailures(ctx context.Context, accountID, deviceID string, failures []proto.PushFailure) error
	// PushFailures is what was recently not stored, newest first.
	PushFailures(ctx context.Context, accountID string, limit int) ([]proto.PushFailureRecord, error)
	// Tombstones is what was removed from the account's computers after since
	// (all of it when since is zero), so a client can drop the copies it took.
	Tombstones(ctx context.Context, accountID string, since time.Time) ([]proto.Tombstone, error)
	// ExpireTombstones deletes removals older than before. It returns how
	// many rows went.
	ExpireTombstones(ctx context.Context, accountID string, before time.Time) (int, error)
	// MetaEvents are title changes after since.
	MetaEvents(ctx context.Context, accountID string, since time.Time) ([]proto.MetaEvent, error)
	// Conflicts are conversations two computers hold with different hashes.
	Conflicts(ctx context.Context, accountID string) ([]proto.Conflict, error)
	// Watermark is the latest time a conversation was pushed for this account.
	Watermark(ctx context.Context, accountID string) (time.Time, error)
	// Projects is every project of the account, or one device's when device
	// is not "".
	Projects(ctx context.Context, accountID, deviceID string) ([]proto.Project, error)
	Sessions(ctx context.Context, accountID string, f proto.SessionFilter) ([]proto.Session, error)
	// Session is one pushed session, payload included.
	Session(ctx context.Context, accountID, deviceID, agent, key string) (proto.Session, error)
	SessionByID(ctx context.Context, accountID, id string) (proto.Session, error)
	// Timeline is one conversation as every computer of the account holds
	// it, merged for reading. It reads only; no copy is changed.
	Timeline(ctx context.Context, accountID, agent, key string) (proto.Timeline, error)

	// Shares: the user's own handing of items between devices.
	Share(ctx context.Context, accountID, fromDevice string, s proto.Share) (int, error)
	// PreviewShare says what a share would hand each target, and what it
	// would replace or collide with there; it keeps nothing.
	PreviewShare(ctx context.Context, accountID, fromDevice string, p proto.Preview) ([]proto.PreviewDevice, error)
	// PreviewDelivery is the same for one delivery waiting in a device's
	// inbox, as that device would take it now.
	PreviewDelivery(ctx context.Context, accountID, deviceID, deliveryID string) (proto.PreviewDevice, error)
	Inbox(ctx context.Context, accountID, deviceID string, includeAcked bool) ([]proto.Delivery, error)
	Ack(ctx context.Context, accountID, deviceID, deliveryID string) error

	// Library.
	PutLibrary(ctx context.Context, accountID string, item proto.LibraryItem) (proto.LibraryItem, error)
	Library(ctx context.Context, accountID, kind string) ([]proto.LibraryItem, error)
	LibraryItem(ctx context.Context, accountID, id string) (proto.LibraryItem, error)
	DeleteLibrary(ctx context.Context, accountID, id string) error

	// Knowledge. IngestKnowledge stores chunks, skipping a chunk whose text
	// hash the account already has; it reports what was added and skipped.
	IngestKnowledge(ctx context.Context, accountID string, chunks []KnowledgeChunk) (added, skipped int, err error)
	// SearchKnowledge finds chunks: by vector distance when vector is not nil
	// and there are embeds to compare, lexically otherwise. limit is already
	// clamped by the caller.
	SearchKnowledge(ctx context.Context, accountID, query string, vector []float32, limit int) ([]proto.KnowledgeHit, error)
}
