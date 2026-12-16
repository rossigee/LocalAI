package studio_test

import (
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/mudler/LocalAI/core/services/studio"
	"github.com/mudler/LocalAI/core/services/studio/agents"
	"github.com/mudler/LocalAI/core/services/studio/builtins"
	"github.com/mudler/LocalAI/core/services/studio/projects"
	"github.com/mudler/LocalAI/core/services/studio/provider"
	"github.com/mudler/LocalAI/core/services/studio/session"
	"github.com/mudler/LocalAI/core/services/studio/store"
	"github.com/mudler/LocalAI/core/services/studio/studiotest"
	"github.com/mudler/LocalAI/core/services/studio/wellknown"
)

var _ = Describe("the default setup of new chats", func() {
	ctx := context.Background()

	type rig struct {
		svc    *studio.Service
		proj   *projects.Service
		agents agents.Store
	}
	newRig := func() rig {
		f := newFiles()
		Expect(f.EnsureHome(ctx, alice)).To(Succeed())
		st, err := store.NewJSON("")
		Expect(err).NotTo(HaveOccurred())
		ps, err := projects.NewJSON("")
		Expect(err).NotTo(HaveOccurred())
		as, err := agents.NewJSON("")
		Expect(err).NotTo(HaveOccurred())
		proj := projects.NewService(projects.Options{Store: ps, Files: f})
		// The groups a setup may name come from the registry the application
		// fills; a test rig registers a plain group, and the service adds
		// saved_agents itself when it has an agents store.
		reg := builtins.NewRegistry()
		build := func(context.Context, builtins.Chat) (session.Tool, bool, string) {
			return session.Tool{}, false, ""
		}
		Expect(reg.Register(builtins.Tool{ID: "web_search", Group: builtins.GroupWeb, Setting: "web", Build: build})).To(Succeed())
		svc, err := studio.New(studio.Deps{Store: st, Provider: provider.New(), StateDir: GinkgoT().TempDir(),
			Harness: studiotest.NewGateHarness(), Files: f, Projects: proj, Agents: as, Builtins: reg})
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(func() { _ = svc.Close(context.Background()) })
		return rig{svc: svc, proj: proj, agents: as}
	}
	write := func(svc *studio.Service, data map[string]any) {
		_, err := svc.WellKnown().Write(ctx, alice, wellknown.WriteRequest{Name: wellknown.Setups, Values: data, Replace: true})
		Expect(err).NotTo(HaveOccurred())
	}
	lean := func() map[string]any {
		return map[string]any{
			"default": "lean",
			"setups": []any{map[string]any{
				"id": "lean", "name": "Lean",
				"tools": map[string]any{
					"builtins_off": []any{"web"},
					"builtins_on":  []any{"saved_agents"},
					"addons_off":   []any{"mail"},
					"mcp_off":      []any{"crm", "connector:c1"},
					"skills_off":   []any{"domain-skill"},
				},
			}},
		}
	}

	It("starts a plain chat from the default setup", func() {
		r := newRig()
		write(r.svc, lean())
		rec, err := r.svc.Create(ctx, alice, studio.CreateInput{Model: "m"})
		Expect(err).NotTo(HaveOccurred())
		Expect(rec.BuiltinsOff).To(Equal([]string{"web"}))
		Expect(rec.BuiltinsOn).To(Equal([]string{"saved_agents"}))
		Expect(rec.AddonsOff).To(Equal([]string{"mail"}))
		Expect(rec.McpOff).To(Equal([]string{"crm", "connector:c1"}))
		Expect(rec.SkillsOff).To(Equal([]string{"domain-skill"}))
	})

	It("keeps the switches the request set", func() {
		r := newRig()
		write(r.svc, lean())
		rec, err := r.svc.Create(ctx, alice, studio.CreateInput{Model: "m", Switches: studio.Switches{
			SkillsOff: []string{"mine"}, McpOff: []string{"connector:mine"}}})
		Expect(err).NotTo(HaveOccurred())
		Expect(rec.SkillsOff).To(Equal([]string{"mine"}))
		Expect(rec.McpOff).To(Equal([]string{"connector:mine"}))
		Expect(rec.AddonsOff).To(Equal([]string{"mail"}), "the setup fills the rest")
	})

	It("applies no setup without a default", func() {
		r := newRig()
		write(r.svc, map[string]any{"setups": []any{map[string]any{"id": "lean", "name": "Lean",
			"tools": map[string]any{"skills_off": []any{"domain-skill"}}}}})
		rec, err := r.svc.Create(ctx, alice, studio.CreateInput{Model: "m"})
		Expect(err).NotTo(HaveOccurred())
		Expect(rec.SkillsOff).To(BeEmpty(), "no default")
	})

	It("leaves a saved agent's chat to the agent", func() {
		r := newRig()
		write(r.svc, lean())
		Expect(r.agents.Put(ctx, owned(agents.Agent{ID: "rev1", Name: "Reviewer"}, alice))).To(Succeed())
		rec, err := r.svc.Create(ctx, alice, studio.CreateInput{Model: "m", AgentID: "rev1"})
		Expect(err).NotTo(HaveOccurred())
		Expect(rec.SkillsOff).To(BeEmpty())
		Expect(rec.McpOff).To(BeEmpty())
	})

	It("leaves a project chat and an unattended run to their own defaults", func() {
		r := newRig()
		write(r.svc, lean())
		p, err := r.proj.Create(ctx, alice, projects.CreateInput{Name: "Acme"})
		Expect(err).NotTo(HaveOccurred())
		rec, err := r.svc.Create(ctx, alice, studio.CreateInput{Model: "m", ProjectID: p.ID})
		Expect(err).NotTo(HaveOccurred())
		Expect(rec.SkillsOff).To(BeEmpty(), "the project decides")

		rec, err = r.svc.CreateAs(ctx, alice, studio.CreateInput{Model: "m"}, studio.Origin{Kind: session.OriginJob})
		Expect(err).NotTo(HaveOccurred())
		Expect(rec.SkillsOff).To(BeEmpty(), "an unattended run has no composer")
	})
})
