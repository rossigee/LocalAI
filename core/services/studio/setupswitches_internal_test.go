package studio

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("the switches of a default setup", func() {
	It("reads only the default setup, tolerantly", func() {
		Expect(setupTools(nil)).To(Equal(Switches{}))
		Expect(setupTools(map[string]any{"setups": []any{map[string]any{"id": "a"}}})).To(Equal(Switches{}), "no default")
		Expect(setupTools(map[string]any{"default": "gone", "setups": []any{map[string]any{"id": "a"}}})).To(Equal(Switches{}), "the default names no setup")

		doc := map[string]any{
			"default": "b",
			"setups": []any{
				map[string]any{"id": "a", "tools": map[string]any{"skills_off": []any{"x"}}},
				map[string]any{"id": "b", "tools": map[string]any{
					"builtins_off": []any{"web", "", 7},
					"builtins_on":  []any{"saved_agents"},
					"addons_off":   []any{"mail"},
					"mcp_off":      []any{"crm"},
					"skills_off":   "not a list",
				}},
			},
		}
		got := setupTools(doc)
		Expect(got.BuiltinsOff).To(Equal([]string{"web"}), "only the strings")
		Expect(got.BuiltinsOn).To(Equal([]string{"saved_agents"}))
		Expect(got.AddonsOff).To(Equal([]string{"mail"}))
		Expect(got.McpOff).To(Equal([]string{"crm"}))
		Expect(got.SkillsOff).To(BeEmpty())
	})

	It("fills only the lists the request left empty", func() {
		setup := Switches{
			BuiltinsOff: []string{"web"}, BuiltinsOn: []string{"saved_agents"},
			AddonsOff: []string{"mail"}, McpOff: []string{"crm"}, SkillsOff: []string{"domain"},
		}
		out := withSetup(setup, Switches{SkillsOff: []string{"mine"}, McpOff: []string{"connector:x"}})
		Expect(out.SkillsOff).To(Equal([]string{"mine"}), "the request wins")
		Expect(out.McpOff).To(Equal([]string{"connector:x"}), "the request wins")
		Expect(out.BuiltinsOff).To(Equal([]string{"web"}))
		Expect(out.BuiltinsOn).To(Equal([]string{"saved_agents"}))
		Expect(out.AddonsOff).To(Equal([]string{"mail"}))

		Expect(withSetup(setup, Switches{})).To(Equal(setup))
	})
})
