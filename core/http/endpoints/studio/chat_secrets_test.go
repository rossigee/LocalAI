package studio

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"
	studiosvc "github.com/mudler/LocalAI/core/services/studio"
)

// fakeSecrets records what the handlers ask of the store.
type fakeSecrets struct{ puts int }

func (f *fakeSecrets) Names(context.Context, string, string) ([]string, error) {
	return []string{"GIT_TOKEN"}, nil
}

func (f *fakeSecrets) Put(context.Context, string, string, string, string) error {
	f.puts++
	return nil
}

func (f *fakeSecrets) Delete(context.Context, string, string, string) error { return nil }

func newSecretsContext(method, target, body string) (echo.Context, *httptest.ResponseRecorder) {
	e := echo.New()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.SetParamNames("id", "name")
	c.SetParamValues("c-1", "GIT_TOKEN")
	return c, rec
}

func TestChatSecretOwnerWithoutAccountsIsTheAnonymousOwner(t *testing.T) {
	h := (&Handlers{}).Apply(WithChatSecrets(&fakeSecrets{}, func() bool { return false }))
	c, _ := newSecretsContext(http.MethodGet, "/api/chats/c-1/secrets", "")
	owner, ok := h.chatSecretOwner(c)
	if !ok || owner != studiosvc.AnonymousPrincipal {
		t.Fatalf("owner = %q, ok = %v; want the anonymous owner, which the add-on adapter also maps the local owner to", owner, ok)
	}
}

func TestChatSecretOwnerWithAccountsNeedsASignedInUser(t *testing.T) {
	h := (&Handlers{}).Apply(WithChatSecrets(&fakeSecrets{}, func() bool { return true }))
	c, rec := newSecretsContext(http.MethodGet, "/api/chats/c-1/secrets", "")
	if err := h.ListChatSecrets(c); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401 for a request with no signed-in user", rec.Code)
	}
}

func TestChatSecretsAbsentStoreAnswers404(t *testing.T) {
	h := (&Handlers{}).Apply(WithChatSecrets(nil, func() bool { return false }))
	const sentinel = "sentinel-value-9f3"
	c, rec := newSecretsContext(http.MethodPut, "/api/chats/c-1/secrets/GIT_TOKEN", `{"value":"`+sentinel+`"}`)
	if err := h.PutChatSecret(c); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 when the server has no chat secrets", rec.Code)
	}
	if strings.Contains(rec.Body.String(), sentinel) {
		t.Fatalf("response echoed the secret value: %s", rec.Body.String())
	}
}
