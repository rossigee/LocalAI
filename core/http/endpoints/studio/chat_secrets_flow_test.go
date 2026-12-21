package studio

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"

	"github.com/labstack/echo/v4"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	studiosvc "github.com/mudler/LocalAI/core/services/studio"
	"github.com/mudler/LocalAI/core/services/studio/agents"
	"github.com/mudler/LocalAI/core/services/studio/chatsecrets"
	"github.com/mudler/LocalAI/core/services/studio/connectors"
	"github.com/mudler/LocalAI/core/services/studio/files"
	"github.com/mudler/LocalAI/core/services/studio/projects"
	"github.com/mudler/LocalAI/core/services/studio/provider"
	"github.com/mudler/LocalAI/core/services/studio/store"
	"github.com/mudler/LocalAI/core/services/studio/studiotest"
	"github.com/mudler/LocalAI/core/services/studio/workspace/blob"
	"github.com/mudler/LocalAI/core/services/studio/workspace/jsonstore"
)

var _ = Describe("the owner's secrets of a chat, with authentication off", func() {
	const sentinel = "sentinel-value-7d2c"

	It("stores a value the owner gives, lists only its name, and hands it to the sandbox for that chat", func() {
		ctx := context.Background()
		st, err := store.NewJSON("")
		Expect(err).NotTo(HaveOccurred())
		ag, err := agents.NewJSON("")
		Expect(err).NotTo(HaveOccurred())
		b, err := blob.NewFS(filepath.Join(GinkgoT().TempDir(), "blobs"))
		Expect(err).NotTo(HaveOccurred())
		ws, err := jsonstore.New(filepath.Join(GinkgoT().TempDir(), "ws"), b, jsonstore.Options{Admin: files.AdminPrincipal})
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(func() { Expect(ws.Close()).To(Succeed()) })
		f := files.New(ws)
		Expect(f.EnsureHome(ctx, studiosvc.AnonymousPrincipal)).To(Succeed())
		ps, err := projects.NewJSON("")
		Expect(err).NotTo(HaveOccurred())
		svc, err := studiosvc.New(studiosvc.Deps{Store: st, Provider: provider.New(), StateDir: GinkgoT().TempDir(),
			Harness: studiotest.NewGateHarness(), Agents: ag, Files: f, Projects: projects.NewService(projects.Options{Store: ps, Files: f})})
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(func() { _ = svc.Close(ctx) })

		db, err := gorm.Open(sqlite.Open(filepath.Join(GinkgoT().TempDir(), "secrets.db")), &gorm.Config{})
		Expect(err).NotTo(HaveOccurred())
		key, err := connectors.NewKey()
		Expect(err).NotTo(HaveOccurred())
		secrets, err := chatsecrets.New(db, func(context.Context) ([]byte, error) { return key, nil })
		Expect(err).NotTo(HaveOccurred())

		chat, err := svc.Create(ctx, "", studiosvc.CreateInput{Title: "scratch", Model: "m"})
		Expect(err).NotTo(HaveOccurred())

		h := New(svc, nil).Apply(WithChatSecrets(secrets, func() bool { return false }))
		e := echo.New()
		e.GET("/api/chats/:id/secrets", h.ListChatSecrets)
		e.PUT("/api/chats/:id/secrets/:name", h.PutChatSecret)
		e.DELETE("/api/chats/:id/secrets/:name", h.DeleteChatSecret)

		do := func(method, path, body string) *httptest.ResponseRecorder {
			req := httptest.NewRequest(method, path, strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)
			return rec
		}
		base := "/api/chats/" + chat.ID + "/secrets"

		rec := do(http.MethodPut, base+"/GIT_CONFIG_VALUE_0", `{"value":"`+sentinel+`"}`)
		Expect(rec.Code).To(Equal(http.StatusNoContent), rec.Body.String())
		Expect(rec.Body.String()).NotTo(ContainSubstring(sentinel))

		rec = do(http.MethodGet, base, "")
		Expect(rec.Code).To(Equal(http.StatusOK), rec.Body.String())
		Expect(rec.Body.String()).To(ContainSubstring("GIT_CONFIG_VALUE_0"))
		Expect(rec.Body.String()).NotTo(ContainSubstring(sentinel))

		// The sandbox reads the chat's secrets under the principal the add-on
		// gateway maps the local owner to (no accounts: the anonymous owner).
		env, err := secrets.Env(ctx, studiosvc.AnonymousPrincipal, chat.ID)
		Expect(err).NotTo(HaveOccurred())
		Expect(env).To(ConsistOf("GIT_CONFIG_VALUE_0=" + sentinel))

		rec = do(http.MethodPut, base+"/BAD-NAME", `{"value":"x"}`)
		Expect(rec.Code).To(Equal(http.StatusBadRequest), rec.Body.String())

		rec = do(http.MethodDelete, base+"/GIT_CONFIG_VALUE_0", "")
		Expect(rec.Code).To(Equal(http.StatusNoContent), rec.Body.String())
		env, err = secrets.Env(ctx, studiosvc.AnonymousPrincipal, chat.ID)
		Expect(err).NotTo(HaveOccurred())
		Expect(env).To(BeEmpty())

		rec = do(http.MethodPut, "/api/chats/no-such-chat/secrets/GIT_TOKEN", `{"value":"x"}`)
		Expect(rec.Code).To(Equal(http.StatusNotFound), rec.Body.String())
	})
})
