package remote_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/mudler/LocalAI/addons/sandbox/internal/remote"
	"github.com/mudler/LocalAI/pkg/addons/contract"
)

// chatHost answers chat.secrets with a fixed reply and records the operation
// it was asked for.
type chatHost struct {
	reply   any
	err     error
	opID    string
	op      string
	callsOf int
}

func (f *chatHost) Do(_ context.Context, opID, op string, _, out any) error {
	f.opID, f.op = opID, op
	f.callsOf++
	if f.err != nil {
		return f.err
	}
	raw, err := json.Marshal(f.reply)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, out)
}

func TestChatSecretsReadsTheChatOfTheCall(t *testing.T) {
	h := &chatHost{reply: map[string]any{"env": []string{"GIT_CONFIG_VALUE_0=Authorization: token x"}}}
	s := remote.New(h, t.TempDir())
	ctx := remote.WithOperation(context.Background(), "op-7")

	env, err := s.ChatSecrets(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(env) != 1 || env[0] != "GIT_CONFIG_VALUE_0=Authorization: token x" {
		t.Fatalf("env = %q", env)
	}
	if h.op != "chat.secrets" || h.opID != "op-7" {
		t.Fatalf("asked %q under %q, want chat.secrets under op-7", h.op, h.opID)
	}
}

func TestChatSecretsNoneWhenNotGrantedOrNoLiveRequest(t *testing.T) {
	for _, code := range []string{contract.HostUnknownOp, contract.HostNoLiveOperation, contract.HostScope} {
		h := &chatHost{err: &contract.HostError{Code: code, Message: "refused"}}
		s := remote.New(h, t.TempDir())
		env, err := s.ChatSecrets(remote.WithOperation(context.Background(), "op-1"))
		if err != nil {
			t.Fatalf("code %s: %v, want no secrets and no error", code, err)
		}
		if len(env) != 0 {
			t.Fatalf("code %s: env = %q", code, env)
		}
	}
}

func TestChatSecretsRefusesOnAnyOtherFailure(t *testing.T) {
	cases := map[string]error{
		"host error":  &contract.HostError{Code: "internal", Message: "boom"},
		"plain error": errors.New("connection reset"),
	}
	for name, failure := range cases {
		h := &chatHost{err: failure}
		s := remote.New(h, t.TempDir())
		if _, err := s.ChatSecrets(remote.WithOperation(context.Background(), "op-1")); err == nil {
			t.Fatalf("%s: no error; the call would run without its credentials", name)
		}
	}
}

func TestChatSecretsNeedsAnOperation(t *testing.T) {
	h := &chatHost{reply: map[string]any{"env": []string{}}}
	s := remote.New(h, t.TempDir())
	if _, err := s.ChatSecrets(context.Background()); err == nil {
		t.Fatal("a call with no operation reached the host")
	}
	if h.callsOf != 0 {
		t.Fatalf("host was asked %d times", h.callsOf)
	}
}
