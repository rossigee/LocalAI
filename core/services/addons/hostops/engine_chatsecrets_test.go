// SPDX-License-Identifier: MIT
package hostops

import (
	"context"
	"net/http"
	"time"

	"github.com/mudler/LocalAI/pkg/addons/contract"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type fakeChatSecrets struct {
	calls []Call
	env   []string
}

func (f *fakeChatSecrets) Env(_ context.Context, c Call) ([]string, error) {
	f.calls = append(f.calls, c)
	return f.env, nil
}

var _ = Describe("Chat secret operations", func() {
	var (
		f    *fixture
		host *fakeChatSecrets
	)
	BeforeEach(func() {
		host = &fakeChatSecrets{env: []string{"GIT_CONFIG_VALUE_0=Authorization: token x"}}
		f = &fixture{inflight: NewInFlight(), seen: &Call{}}
		f.b = New(f.inflight, func(_, feature string) bool { return feature == "chats" }, contract.DefaultLimits())
		Expect(RegisterChatSecrets(f.b, host)).To(Succeed())
		f.h = f.b.Handler("sandbox", "secret", []string{"chat."})
	})
	live := func(addon, resource string) {
		e := env(addon, "op1", "read", time.Now().Add(time.Minute))
		e.Request.ResourceID = resource
		DeferCleanup(f.inflight.Begin(e))
	}

	It("returns the secrets of the chat of the live call to the sandbox add-on", func() {
		live("sandbox", "c-abc")
		code, out := f.call("secret", "op1", "chat.secrets", `{}`)
		Expect(code).To(Equal(http.StatusOK), "%+v", out.Error)
		Expect(string(out.Result)).To(MatchJSON(`{"env":["GIT_CONFIG_VALUE_0=Authorization: token x"]}`))
		Expect(host.calls).To(HaveLen(1))
		Expect(host.calls[0].ResourceID).To(Equal("c-abc"))
	})

	It("refuses any add-on other than the sandbox", func() {
		f.h = f.b.Handler("other", "secret", []string{"chat."})
		live("other", "c-abc")
		code, _ := f.call("secret", "op1", "chat.secrets", `{}`)
		Expect(code).To(Equal(http.StatusForbidden))
		Expect(host.calls).To(BeEmpty())
	})

	It("refuses a call that no chat made", func() {
		live("sandbox", "")
		code, _ := f.call("secret", "op1", "chat.secrets", `{}`)
		Expect(code).NotTo(Equal(http.StatusOK))
		Expect(host.calls).To(BeEmpty())
	})
})
