// Package chatsecrets keeps the secrets an owner gives a chat, such as a git
// credential for the chat's sandbox. Values are sealed at rest with the same
// AES-256-GCM sealer as the connector bindings, and the additional data ties
// each value to its owner, chat and name. The sandbox reads them as
// environment entries of its commands (runner.BashOptions.Secrets); the value
// is never returned by the store's read methods, only its name.
package chatsecrets

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/mudler/LocalAI/core/services/studio/connectors"
	"github.com/mudler/LocalAI/core/services/studio/sandbox/runner"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Limits of a chat secret.
const (
	// MaxValue is the longest value a secret may hold.
	MaxValue = 4096
	// MaxPerChat bounds how many secrets one chat may hold.
	MaxPerChat = 16
)

// ErrInvalid is a name or value that is not allowed.
var ErrInvalid = errors.New("invalid chat secret")

var nameRE = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,63}$`)

// row is one sealed secret. The primary key is the owner, the chat and the name.
type row struct {
	Owner        string    `gorm:"primaryKey;size:255"`
	Conversation string    `gorm:"primaryKey;size:64"`
	Name         string    `gorm:"primaryKey;size:64"`
	Sealed       []byte    `gorm:"not null"`
	UpdatedAt    time.Time `gorm:"not null"`
}

func (row) TableName() string { return "studio_chat_secrets" }

// KeyFunc returns the sealing key, creating it on first use.
type KeyFunc func(ctx context.Context) ([]byte, error)

// Store keeps the sealed secrets of the chats.
type Store struct {
	db  *gorm.DB
	key KeyFunc
}

// New returns a store on db, sealing with the key from key. It creates its table.
func New(db *gorm.DB, key KeyFunc) (*Store, error) {
	if db == nil || key == nil {
		return nil, errors.New("chatsecrets: a database and a key are required")
	}
	if err := db.AutoMigrate(&row{}); err != nil {
		return nil, err
	}
	return &Store{db: db, key: key}, nil
}

func (s *Store) sealer(ctx context.Context) (*connectors.Sealer, error) {
	k, err := s.key(ctx)
	if err != nil {
		return nil, err
	}
	return connectors.NewSealer(k)
}

// aad ties a sealed value to its owner, chat and name.
func aad(owner, conv, name string) string {
	return "chatsecret|" + owner + "|" + conv + "|" + name
}

// Put stores value under name for one chat of one owner, replacing any value
// the chat held under that name.
func (s *Store) Put(ctx context.Context, owner, conv, name, value string) error {
	if owner == "" || conv == "" {
		return fmt.Errorf("%w: an owner and a chat are required", ErrInvalid)
	}
	if !nameRE.MatchString(name) {
		return fmt.Errorf("%w: the name must be upper-case letters, digits and underscores, starting with a letter", ErrInvalid)
	}
	if value == "" || len(value) > MaxValue || strings.ContainsAny(value, "\x00\n\r") {
		return fmt.Errorf("%w: the value must be 1 to %d characters with no line breaks", ErrInvalid, MaxValue)
	}
	seal, err := s.sealer(ctx)
	if err != nil {
		return err
	}
	sealed, err := seal.Seal(aad(owner, conv, name), []byte(value))
	if err != nil {
		return err
	}
	var count int64
	if err := s.db.WithContext(ctx).Model(&row{}).Where("owner = ? AND conversation = ?", owner, conv).Count(&count).Error; err != nil {
		return err
	}
	var exists int64
	if err := s.db.WithContext(ctx).Model(&row{}).Where("owner = ? AND conversation = ? AND name = ?", owner, conv, name).Count(&exists).Error; err != nil {
		return err
	}
	if exists == 0 && count >= MaxPerChat {
		return fmt.Errorf("%w: a chat holds at most %d secrets", ErrInvalid, MaxPerChat)
	}
	return s.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "owner"}, {Name: "conversation"}, {Name: "name"}},
		UpdateAll: true,
	}).Create(&row{Owner: owner, Conversation: conv, Name: name, Sealed: sealed, UpdatedAt: time.Now()}).Error
}

// Delete removes one secret of a chat. Removing a name the chat does not hold is not an error.
func (s *Store) Delete(ctx context.Context, owner, conv, name string) error {
	return s.db.WithContext(ctx).Where("owner = ? AND conversation = ? AND name = ?", owner, conv, name).Delete(&row{}).Error
}

// Names lists the names of a chat's secrets, never their values.
func (s *Store) Names(ctx context.Context, owner, conv string) ([]string, error) {
	var rows []row
	if err := s.db.WithContext(ctx).Select("name").Where("owner = ? AND conversation = ?", owner, conv).Order("name").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.Name)
	}
	return out, nil
}

// Env returns the secrets of a chat as NAME=value entries, for a sandbox command.
func (s *Store) Env(ctx context.Context, owner, conv string) ([]string, error) {
	var rows []row
	if err := s.db.WithContext(ctx).Where("owner = ? AND conversation = ?", owner, conv).Order("name").Find(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	seal, err := s.sealer(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		plain, err := seal.Open(aad(owner, conv, r.Name), r.Sealed)
		if err != nil {
			return nil, fmt.Errorf("chatsecrets: the secret %s does not open: %w", r.Name, err)
		}
		out = append(out, r.Name+"="+string(plain))
	}
	return out, nil
}

// BashSecrets adapts the store to runner.BashOptions.Secrets: the secrets of
// the chat of the call in ctx. A call without a chat gets none. A read error
// is returned, so the call is refused rather than run without its credentials.
func (s *Store) BashSecrets() func(ctx context.Context) ([]string, error) {
	return func(ctx context.Context) ([]string, error) {
		req, ok := runner.RequestFrom(ctx)
		if !ok || req.User == "" || req.Conversation == "" {
			return nil, nil
		}
		return s.Env(ctx, req.User, req.Conversation)
	}
}
