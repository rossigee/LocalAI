package studio

import (
	"context"
	"errors"
	"net/http"

	"github.com/labstack/echo/v4"
	studiosvc "github.com/mudler/LocalAI/core/services/studio"
	"github.com/mudler/LocalAI/core/services/studio/chatsecrets"
	"github.com/mudler/xlog"
)

// ChatSecretStore keeps the secrets an owner gives a chat. Values are written
// and never read back over the API: a list returns names only.
type ChatSecretStore interface {
	Names(ctx context.Context, owner, conv string) ([]string, error)
	Put(ctx context.Context, owner, conv, name, value string) error
	Delete(ctx context.Context, owner, conv, name string) error
}

// WithChatSecrets gives the chat routes the store of the secrets of a chat.
// hasAccounts says whether the server keeps user accounts: without them a
// request with no signed-in user is the anonymous owner, as the chat's own
// add-on calls map it (see addonWorkspacePrincipal). A nil store answers 404.
func WithChatSecrets(store ChatSecretStore, hasAccounts func() bool) HandlerOption {
	return func(h *Handlers) {
		h.secrets = store
		h.secretsAccounts = hasAccounts
	}
}

// chatSecretOwner is the owner the secrets of a chat are kept under. It is the
// principal the chat's add-on calls resolve to (see addonWorkspacePrincipal),
// so a secret the owner gives is the one the sandbox reads.
func (h *Handlers) chatSecretOwner(c echo.Context) (string, bool) {
	if u := effectiveUserID(c); u != "" {
		return u, true
	}
	if h.secretsAccounts != nil && h.secretsAccounts() {
		return "", false
	}
	return studiosvc.AnonymousPrincipal, true
}

// secretsReady answers the request when the store or the owner is missing, and
// reports whether the handler may go on.
func (h *Handlers) secretsReady(c echo.Context) (string, bool, error) {
	if h.secrets == nil {
		return "", false, fail(c, http.StatusNotFound, typeNotFound, "chat secrets are not available on this server")
	}
	owner, ok := h.chatSecretOwner(c)
	if !ok {
		return "", false, fail(c, http.StatusUnauthorized, typeAuthz, "sign in to manage the secrets of a chat")
	}
	return owner, true, nil
}

// chatSecretBody is the body of a PUT: the value of one secret.
type chatSecretBody struct {
	Value string `json:"value"`
}

// ListChatSecrets returns the names of the secrets of a chat.
// @Summary List the names of a chat's secrets.
// @Description Names only: a value is never returned. A chat the caller does not own is 404.
// @Tags chats
// @Param id path string true "conversation id"
// @Success 200 {object} map[string][]string "names"
// @Router /api/chats/{id}/secrets [get]
func (h *Handlers) ListChatSecrets(c echo.Context) error {
	owner, ok, err := h.secretsReady(c)
	if !ok {
		return err
	}
	ctx := c.Request().Context()
	if _, err := h.svc.ChatAccess(ctx, owner, c.Param("id")); err != nil {
		return failFor(c, err)
	}
	names, err := h.secrets.Names(ctx, owner, c.Param("id"))
	if err != nil {
		return failFor(c, err)
	}
	if names == nil {
		names = []string{}
	}
	return c.JSON(http.StatusOK, map[string][]string{"names": names})
}

// PutChatSecret sets one secret of a chat. The value is never echoed.
// @Summary Set a secret of a chat.
// @Description The name is upper-case letters, digits and underscores, starting with a letter. The value is 1 to 4096 characters with no line breaks, and a chat holds at most 16 secrets. The value is given to the commands of the chat as an environment entry; a command that names it is refused.
// @Tags chats
// @Param id path string true "conversation id"
// @Param name path string true "secret name"
// @Param body body chatSecretBody true "the value"
// @Success 204 "stored"
// @Router /api/chats/{id}/secrets/{name} [put]
func (h *Handlers) PutChatSecret(c echo.Context) error {
	owner, ok, err := h.secretsReady(c)
	if !ok {
		return err
	}
	var in chatSecretBody
	if err := c.Bind(&in); err != nil {
		return fail(c, http.StatusBadRequest, typeInvalid, "the body must be {value}")
	}
	ctx := c.Request().Context()
	if _, err := h.svc.ChatAccess(ctx, owner, c.Param("id")); err != nil {
		return failFor(c, err)
	}
	if err := h.secrets.Put(ctx, owner, c.Param("id"), c.Param("name"), in.Value); err != nil {
		if errors.Is(err, chatsecrets.ErrInvalid) {
			return fail(c, http.StatusBadRequest, typeInvalid, err.Error())
		}
		xlog.Error("studio: storing a chat secret failed", "path", c.Request().URL.Path)
		return failFor(c, err)
	}
	return c.NoContent(http.StatusNoContent)
}

// DeleteChatSecret removes one secret of a chat.
// @Summary Remove a secret of a chat.
// @Tags chats
// @Param id path string true "conversation id"
// @Param name path string true "secret name"
// @Success 204 "removed"
// @Router /api/chats/{id}/secrets/{name} [delete]
func (h *Handlers) DeleteChatSecret(c echo.Context) error {
	owner, ok, err := h.secretsReady(c)
	if !ok {
		return err
	}
	ctx := c.Request().Context()
	if _, err := h.svc.ChatAccess(ctx, owner, c.Param("id")); err != nil {
		return failFor(c, err)
	}
	if err := h.secrets.Delete(ctx, owner, c.Param("id"), c.Param("name")); err != nil {
		if errors.Is(err, chatsecrets.ErrInvalid) {
			return fail(c, http.StatusBadRequest, typeInvalid, err.Error())
		}
		return failFor(c, err)
	}
	return c.NoContent(http.StatusNoContent)
}
