package application

import (
	"context"

	"github.com/mudler/LocalAI/core/services/addons/hostops"
	"github.com/mudler/LocalAI/core/services/studio/chatsecrets"
	"github.com/mudler/LocalAI/core/services/studio/connectors"
	"github.com/mudler/xlog"
)

// initStudioChatSecrets opens the store of the secrets the owners give their
// chats. It sits on the authentication database with the sealing key of the
// connector store, so it exists only where that database does; elsewhere the
// chats have no secrets and the sandbox reads none.
func (a *Application) initStudioChatSecrets() {
	if a.authDB == nil || a.studioConnStore == nil {
		return
	}
	conn := a.studioConnStore
	st, err := chatsecrets.New(a.authDB, func(ctx context.Context) ([]byte, error) {
		return conn.EnsureKey(ctx, connectors.NewKey)
	})
	if err != nil {
		xlog.Warn("Chat secrets disabled: failed to initialise their store", "error", err)
		return
	}
	a.studioChatSecrets = st
}

// StudioChatSecrets returns the store of the secrets of the chats, or nil when
// this server has none (no authentication database).
func (a *Application) StudioChatSecrets() *chatsecrets.Store {
	return a.studioChatSecrets
}

// RegisterAddonChatSecrets registers chat.secrets, the operation the Sandbox
// add-on uses to read a chat's secrets. It registers nothing when this process
// has no host operation channel or no secret store.
func (a *Application) RegisterAddonChatSecrets() error {
	if a.addonHostOps == nil || a.studioChatSecrets == nil {
		return nil
	}
	return hostops.RegisterChatSecrets(a.addonHostOps.Broker, chatSecretsHost{a: a})
}

// chatSecretsHost maps the live call to the chat principal and reads its secrets.
type chatSecretsHost struct{ a *Application }

// Env returns the secrets of the chat of the call. The owner is the principal
// the chat's other add-on calls use, so a secret given by its owner is read
// back for that owner's chat and no other.
func (h chatSecretsHost) Env(ctx context.Context, c hostops.Call) ([]string, error) {
	owner := addonWorkspacePrincipal(h.a.authDB != nil)(c.Actor)
	if owner == "" {
		return nil, nil
	}
	return h.a.studioChatSecrets.Env(ctx, owner, c.ResourceID)
}
