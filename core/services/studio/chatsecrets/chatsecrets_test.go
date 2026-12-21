package chatsecrets

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mudler/LocalAI/core/services/studio/connectors"
	"github.com/mudler/LocalAI/core/services/studio/sandbox/runner"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func newStore(t *testing.T) (*Store, *gorm.DB) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "secrets.db")), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	key, err := connectors.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(db, func(context.Context) ([]byte, error) { return key, nil })
	if err != nil {
		t.Fatal(err)
	}
	return s, db
}

func mustPut(t *testing.T, s *Store, owner, conv, name, value string) {
	t.Helper()
	if err := s.Put(context.Background(), owner, conv, name, value); err != nil {
		t.Fatalf("put %s: %v", name, err)
	}
}

func TestEnvRoundTripAndNamesHideValues(t *testing.T) {
	s, _ := newStore(t)
	ctx := context.Background()
	mustPut(t, s, "alice", "c1", "GIT_CONFIG_VALUE_0", "Authorization: token abcdef0123456789")
	mustPut(t, s, "alice", "c1", "OTHER_TOKEN", "zzzz0000yyyy1111")

	env, err := s.Env(ctx, "alice", "c1")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"GIT_CONFIG_VALUE_0=Authorization: token abcdef0123456789", "OTHER_TOKEN=zzzz0000yyyy1111"}
	if strings.Join(env, "\n") != strings.Join(want, "\n") {
		t.Fatalf("env = %q, want %q", env, want)
	}

	names, err := s.Names(ctx, "alice", "c1")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(names, ",") != "GIT_CONFIG_VALUE_0,OTHER_TOKEN" {
		t.Fatalf("names = %v", names)
	}
	for _, n := range names {
		if strings.Contains(n, "abcdef") || strings.Contains(n, "zzzz") {
			t.Fatalf("a name carries a value: %q", n)
		}
	}
}

func TestPutReplacesAndDeleteRemoves(t *testing.T) {
	s, _ := newStore(t)
	ctx := context.Background()
	mustPut(t, s, "alice", "c1", "TOKEN_A", "first-value-123")
	mustPut(t, s, "alice", "c1", "TOKEN_A", "second-value-456")
	env, _ := s.Env(ctx, "alice", "c1")
	if len(env) != 1 || env[0] != "TOKEN_A=second-value-456" {
		t.Fatalf("after replace env = %q", env)
	}
	if err := s.Delete(ctx, "alice", "c1", "TOKEN_A"); err != nil {
		t.Fatal(err)
	}
	env, _ = s.Env(ctx, "alice", "c1")
	if len(env) != 0 {
		t.Fatalf("after delete env = %q", env)
	}
	if err := s.Delete(ctx, "alice", "c1", "TOKEN_A"); err != nil {
		t.Fatalf("deleting a missing name must not fail: %v", err)
	}
}

func TestChatsAndOwnersAreIsolated(t *testing.T) {
	s, _ := newStore(t)
	ctx := context.Background()
	mustPut(t, s, "alice", "c1", "TOKEN_A", "alice-c1-secret")
	for _, c := range [][2]string{{"alice", "c2"}, {"bob", "c1"}} {
		env, err := s.Env(ctx, c[0], c[1])
		if err != nil {
			t.Fatal(err)
		}
		if len(env) != 0 {
			t.Fatalf("%v sees %q", c, env)
		}
	}
}

func TestRejectsBadNamesAndValues(t *testing.T) {
	s, _ := newStore(t)
	ctx := context.Background()
	cases := map[string]string{
		"lower":     "value-value-value",
		"1LEADING":  "value-value-value",
		"HAS-DASH":  "value-value-value",
		"GOOD_NAME": "",
		"GOOD_NAM2": "line\nbreak",
		"GOOD_NAM3": strings.Repeat("x", MaxValue+1),
	}
	for name, value := range cases {
		if err := s.Put(ctx, "alice", "c1", name, value); !errors.Is(err, ErrInvalid) {
			t.Fatalf("Put(%q, len %d) error = %v, want ErrInvalid", name, len(value), err)
		}
	}
	if err := s.Put(ctx, "", "c1", "GOOD_NAME", "value-value-value"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("empty owner accepted: %v", err)
	}
}

func TestPerChatLimit(t *testing.T) {
	s, _ := newStore(t)
	ctx := context.Background()
	for i := 0; i < MaxPerChat; i++ {
		mustPut(t, s, "alice", "c1", fmt.Sprintf("SECRET_%02d", i), "value-value-value")
	}
	if err := s.Put(ctx, "alice", "c1", "SECRET_EXTRA", "value-value-value"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("limit not enforced: %v", err)
	}
	// Replacing an existing name is not a new secret.
	if err := s.Put(ctx, "alice", "c1", "SECRET_00", "replaced-value-1"); err != nil {
		t.Fatalf("replacing within the limit failed: %v", err)
	}
}

func TestSealedValueCannotBeMovedBetweenNames(t *testing.T) {
	s, db := newStore(t)
	ctx := context.Background()
	mustPut(t, s, "alice", "c1", "TOKEN_A", "alice-token-aaaa")
	mustPut(t, s, "alice", "c1", "TOKEN_B", "alice-token-bbbb")

	var a, b row
	db.Where("name = ?", "TOKEN_A").First(&a)
	db.Where("name = ?", "TOKEN_B").First(&b)
	// Copy A's sealed bytes onto B: the additional data no longer matches.
	if err := db.Model(&row{}).Where("name = ?", "TOKEN_B").Update("sealed", a.Sealed).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := s.Env(ctx, "alice", "c1"); err == nil {
		t.Fatal("a value moved to another name opened")
	}
	if bytes.Equal(a.Sealed, b.Sealed) {
		t.Fatal("two values sealed to the same bytes")
	}
}

func TestBashSecretsUsesTheChatOfTheCall(t *testing.T) {
	s, _ := newStore(t)
	mustPut(t, s, "alice", "c1", "GIT_CONFIG_VALUE_0", "Authorization: token c1-secret-value")
	fn := s.BashSecrets()

	ctx := runner.WithRequest(context.Background(), runner.Request{User: "alice", Conversation: "c1"})
	env, err := fn(ctx)
	if err != nil || len(env) != 1 {
		t.Fatalf("chat c1 env = %q, err %v", env, err)
	}

	other := runner.WithRequest(context.Background(), runner.Request{User: "alice", Conversation: "c2"})
	env, err = fn(other)
	if err != nil || len(env) != 0 {
		t.Fatalf("chat c2 env = %q, err %v", env, err)
	}

	env, err = fn(context.Background())
	if err != nil || len(env) != 0 {
		t.Fatalf("call without a chat env = %q, err %v", env, err)
	}
}

func TestNewRequiresDatabaseAndKey(t *testing.T) {
	if _, err := New(nil, nil); err == nil {
		t.Fatal("New accepted nil arguments")
	}
}
