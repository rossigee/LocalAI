package projects_test

import (
	"context"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/mudler/LocalAI/core/services/studio/files"
	"github.com/mudler/LocalAI/core/services/studio/projects"
	"github.com/mudler/LocalAI/core/services/studio/workspace"
	"github.com/mudler/LocalAI/core/services/studio/workspace/blob"
	"github.com/mudler/LocalAI/core/services/studio/workspace/jsonstore"
)

var _ = Describe("Project access.groups grants", func() {
	var (
		ctx   context.Context
		f     *files.Service
		svc   *projects.Service
		abs   string
		grant func() map[string]workspace.Mode
	)

	BeforeEach(func() {
		ctx = context.Background()
		blobs, err := blob.NewFS(filepath.Join(GinkgoT().TempDir(), "blobs"))
		Expect(err).NotTo(HaveOccurred())
		ws, err := jsonstore.New(filepath.Join(GinkgoT().TempDir(), "ws"), blobs, jsonstore.Options{Admin: files.AdminPrincipal})
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(func() { _ = ws.Close() })
		f = files.New(ws)
		store, err := projects.NewJSON("")
		Expect(err).NotTo(HaveOccurred())
		svc = projects.NewService(projects.Options{Store: store, Files: f})

		grant = func() map[string]workspace.Mode {
			gl, ok := f.Store().(workspace.GrantLister)
			Expect(ok).To(BeTrue())
			grants, err := gl.Grants(ctx, workspace.Actor{Principal: workspace.StudioAdmin}, abs)
			Expect(err).NotTo(HaveOccurred())
			out := map[string]workspace.Mode{}
			for _, g := range grants {
				out[g.Principal] = g.Mode
			}
			return out
		}
	})

	// projectFolder resolves the project folder once the project exists.
	projectFolder := func(owner, slug string) {
		var err error
		abs, err = f.Abs(owner, "/Projects/"+slug)
		Expect(err).NotTo(HaveOccurred())
	}

	It("grants each group its mode on the project folder", func() {
		_, err := svc.Create(ctx, "alice", projects.CreateInput{
			Name:   "Acme",
			Access: projects.Access{Groups: []projects.AccessGrant{{Name: "Staff", Mode: "write"}, {Name: "developer"}}},
		})
		Expect(err).NotTo(HaveOccurred())
		projectFolder("alice", "acme")
		Expect(grant()).To(HaveKeyWithValue("oidc-group:staff", workspace.ModeWrite))
		Expect(grant()).To(HaveKeyWithValue("oidc-group:developer", workspace.ModeRead))
	})

	It("revokes a group grant that the manifest no longer names", func() {
		p, err := svc.Create(ctx, "alice", projects.CreateInput{
			Name:   "Acme",
			Access: projects.Access{Groups: []projects.AccessGrant{{Name: "staff"}, {Name: "developer"}}},
		})
		Expect(err).NotTo(HaveOccurred())
		projectFolder("alice", "acme")
		Expect(grant()).To(HaveKey("oidc-group:staff"))

		_, err = svc.Update(ctx, "alice", p.ID, projects.UpdateInput{
			Access: &projects.Access{Groups: []projects.AccessGrant{{Name: "developer", Mode: "write"}}},
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(grant()).ToNot(HaveKey("oidc-group:staff"))
		Expect(grant()).To(HaveKeyWithValue("oidc-group:developer", workspace.ModeWrite))
	})

	It("matches a token group whatever the case of the project entry", func() {
		_, err := svc.Create(ctx, "alice", projects.CreateInput{
			Name:   "Acme",
			Access: projects.Access{Groups: []projects.AccessGrant{{Name: "Developer"}}},
		})
		Expect(err).NotTo(HaveOccurred())
		projectFolder("alice", "acme")
		// The claim side is lowercased by normalizeOIDCGroups in package auth,
		// so the principal the user carries is this one.
		Expect(grant()).To(HaveKey("oidc-group:developer"))
		Expect(grant()).ToNot(HaveKey("oidc-group:Developer"))
	})
})
