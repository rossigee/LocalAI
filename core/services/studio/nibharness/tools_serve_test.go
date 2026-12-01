package nibharness

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/mudler/LocalAI/core/services/studio/session"
)

// schemasOfStudioBuiltinsWithoutRequired mirrors, verbatim, the built-in
// tool schemas that do not declare "required" (savedagents.go,
// collections.go, changetools.go, triggertools.go, looptools.go,
// waitagents.go, pageerrors.go). Providers that validate tool schemas
// against a metaschema reject the whole request when any tool schema is
// missing "required", so every object schema served by the harness must
// carry the key.
var schemasOfStudioBuiltinsWithoutRequired = map[string]string{
	"list_agents":      `{"type":"object","properties":{}}`,
	"list_collections": `{"type":"object","properties":{}}`,
	"revert_change":    `{"type":"object","properties":{"id":{"type":"string","description":"The id of an applied proposal."}}}`,
	"list_triggers":    `{"type":"object","properties":{"ref":{"type":"string","description":"The ref of one trigger, from an earlier list_triggers; only that trigger is listed."},"include_prompt":{"type":"boolean","description":"With ref: also return the prompt, the schedule text and the plan of that one trigger."}}}`,
	"update_trigger":   `{"type":"object","properties":{"ref":{"type":"string"},"name":{"type":"string"}},"additionalProperties":false}`,
	"loop_done":        `{"type":"object","properties":{"summary":{"type":"string","maxLength":300,"description":"One short sentence about what the loop did."}}}`,
	"wait_agents":      `{"type":"object","properties":{"ids":{"type":"array","items":{"type":"string"},"description":"Ids of the sub-agents. Omit for all that run now."},"mode":{"type":"string","enum":["all","any_failed_or_all"],"description":"all (default) or any_failed_or_all."},"timeout":{"type":"string","description":"How long to wait at most."}}}`,
	"page_errors":      `{"type":"object","properties":{"name":{"type":"string","description":"The folder name of the page, for example reading-tracker."}}}`,
}

// Serves the offending built-ins as the harness does and asserts that every
// object schema the client receives carries a "required" array. Fails before
// the fix: the served schemas omit "required" and strict providers (e.g.
// Cloudflare Workers AI) reject the whole request with "On schema['required']:
// None".
var _ = Describe("tool server", func() {
	It("serves every object schema with a required array", func() {
		var tools []session.Tool
		for name, schema := range schemasOfStudioBuiltinsWithoutRequired {
			tools = append(tools, session.Tool{
				Name:        name,
				Description: "test tool " + name,
				Schema:      json.RawMessage(schema),
				Run:         func(context.Context, json.RawMessage) (string, error) { return "ok", nil },
			})
		}

		srv, transport, err := newToolServer(tools, nil, nil)
		Expect(err).ToNot(HaveOccurred())

		ctx, cancel := context.WithCancel(context.Background())
		DeferCleanup(cancel)
		go srv.start(ctx)
		DeferCleanup(srv.stop)

		client := mcp.NewClient(&mcp.Implementation{Name: "required-check", Version: "v0"}, nil)
		cs, err := client.Connect(ctx, transport, nil)
		Expect(err).ToNot(HaveOccurred())
		DeferCleanup(cs.Close)

		res, err := cs.ListTools(ctx, &mcp.ListToolsParams{})
		Expect(err).ToNot(HaveOccurred())
		Expect(res.Tools).To(HaveLen(len(tools)))
		for _, tool := range res.Tools {
			raw, err := json.Marshal(tool.InputSchema)
			Expect(err).ToNot(HaveOccurred(), tool.Name)
			var schema map[string]any
			Expect(json.Unmarshal(raw, &schema)).To(Succeed(), tool.Name)
			Expect(missingRequired(schema, tool.Name)).To(BeEmpty())
		}
	})
})

// missingRequired returns the path of every object schema under node that
// lacks a "required" array.
func missingRequired(node any, path string) []string {
	var missing []string
	switch n := node.(type) {
	case map[string]any:
		if _, hasProps := n["properties"]; hasProps || n["type"] == "object" {
			if _, ok := n["required"].([]any); !ok {
				missing = append(missing, path)
			}
		}
		for k, v := range n {
			missing = append(missing, missingRequired(v, path+"."+k)...)
		}
	case []any:
		for i, item := range n {
			missing = append(missing, missingRequired(item, fmt.Sprintf("%s[%d]", path, i))...)
		}
	}
	return missing
}
