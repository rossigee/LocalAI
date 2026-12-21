//go:build linux || darwin

package runner_test

import (
	"context"
	"errors"
	"time"

	"github.com/mudler/LocalAI/core/services/studio/sandbox/runner"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// The chat's secrets reach the command as environment entries, never reach
// the model in the output, and a command that names one is refused.
var _ = Describe("bash with chat secrets", func() {
	const token = "tok_9f3c2a7d51be4e08"

	secrets := func() runner.BashOptions {
		return runner.BashOptions{
			MaxTimeout: time.Minute,
			Secrets: func(ctx context.Context) ([]string, error) {
				return []string{"GIT_CONFIG_VALUE_0=Authorization: token " + token}, nil
			},
		}
	}

	It("gives the command the secret in its environment", func() {
		e := newToolEnvWith(secrets(), false)
		out := e.must("bash", m("command", `printf %s "$GIT_CONFIG_VALUE_0" | wc -c`))
		Expect(out).To(ContainSubstring("41"))
	})

	It("scrubs the secret from the output", func() {
		e := newToolEnvWith(secrets(), false)
		out := e.must("bash", m("command", `printf 'value is %s\n' "$GIT_CONFIG_VALUE_0"`))
		Expect(out).NotTo(ContainSubstring(token))
		Expect(out).To(ContainSubstring("[redacted]"))
	})

	It("refuses a command that names the secret", func() {
		e := newToolEnvWith(secrets(), false)
		_, err := e.call("bash", m("command", "echo "+token))
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("names a secret of this chat"))
	})

	It("refuses the call when the secrets cannot be read", func() {
		e := newToolEnvWith(runner.BashOptions{
			MaxTimeout: time.Minute,
			Secrets: func(ctx context.Context) ([]string, error) {
				return nil, errors.New("store unavailable")
			},
		}, false)
		_, err := e.call("bash", m("command", "echo hello"))
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("nothing was run"))
	})

	It("runs commands unchanged when the chat has no secrets", func() {
		e := newToolEnvWith(runner.BashOptions{MaxTimeout: time.Minute}, false)
		out := e.must("bash", m("command", `printf %s "${GIT_CONFIG_VALUE_0:-none}"`))
		Expect(out).To(ContainSubstring("none"))
	})
})
