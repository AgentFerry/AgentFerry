// Package store keeps the server's accounts, devices, pushed projects and
// sessions, shares, library and (later) knowledge chunks. Store is the
// interface the API talks to; Postgres is the implementation, and an
// in-memory one exists for tests and a quick start without a database.
package store

import (
	"context"
	"errors"

	"github.com/agentferry/agentferry/server/internal/proto"
)

// ErrNotFound is a row that is not there, or not this account's.
var ErrNotFound = errors.New("not found")

// ErrTaken is a username or device that is already used.
var ErrTaken = errors.New("already taken")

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
	// Projects is every project of the account, or one device's when device
	// is not "".
	Projects(ctx context.Context, accountID, deviceID string) ([]proto.Project, error)
	Sessions(ctx context.Context, accountID string, f proto.SessionFilter) ([]proto.Session, error)
	// Session is one pushed session, payload included.
	Session(ctx context.Context, accountID, deviceID, agent, key string) (proto.Session, error)
	SessionByID(ctx context.Context, accountID, id string) (proto.Session, error)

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
}
