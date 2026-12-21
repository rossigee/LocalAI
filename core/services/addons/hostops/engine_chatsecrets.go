package hostops

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

// ChatSecretsTimeout bounds one chat.secrets call: a local read.
const ChatSecretsTimeout = 10 * time.Second

// sandboxAddonID is the only add-on that may read a chat's secrets.
const sandboxAddonID = "sandbox"

// ChatSecretsHost reads the secrets of the chat of a live call as NAME=value
// entries for a sandbox command. The host maps the call's actor and chat to
// its own owner and chat keys.
type ChatSecretsHost interface {
	Env(ctx context.Context, c Call) ([]string, error)
}

// RegisterChatSecrets registers chat.secrets. The owner and the chat come from
// the host's record of the live call, never from the arguments, so a sandbox
// can read only the secrets of the chat it is running a command for. Only the
// Sandbox add-on may call it.
func RegisterChatSecrets(b *Broker, h ChatSecretsHost) error {
	if h == nil {
		return nil
	}
	return b.Register(Spec{Op: "chat.secrets", Scope: "read", Feature: featureChats, Timeout: ChatSecretsTimeout, Handler: func(ctx context.Context, c Call) (json.RawMessage, error) {
		if c.AddonID != sandboxAddonID {
			return nil, fmt.Errorf("%w: only the sandbox add-on reads chat secrets", ErrForbidden)
		}
		if c.ResourceID == "" || c.Actor.UserID == "" {
			return nil, fmt.Errorf("%w: no chat of a person made this call", ErrBadRequest)
		}
		env, err := h.Env(ctx, c)
		if err != nil {
			return nil, err
		}
		if env == nil {
			env = []string{}
		}
		return json.Marshal(struct {
			Env []string `json:"env"`
		}{env})
	}})
}
