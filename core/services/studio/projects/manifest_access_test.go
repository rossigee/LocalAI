package projects_test

import (
	"fmt"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/mudler/LocalAI/core/services/studio/projects"
)

func manifestWithGroups(groups string) []byte {
	return []byte(`{"version": 1, "id": "p-1", "name": "Client work", "access": {"groups": ` + groups + `}}`)
}

var _ = Describe("Manifest access.groups", func() {
	It("defaults a group without a mode to read", func() {
		m, err := projects.ParseManifest(manifestWithGroups(`[{"name": "developer"}]`))
		Expect(err).ToNot(HaveOccurred())
		Expect(m.Access.Groups).To(Equal([]projects.AccessGrant{{Name: "developer", Mode: "read"}}))
	})

	It("trims and lowercases names and lowercases modes", func() {
		m, err := projects.ParseManifest(manifestWithGroups(`[{"name": "  Staff ", "mode": " WRITE "}]`))
		Expect(err).ToNot(HaveOccurred())
		Expect(m.Access.Groups).To(Equal([]projects.AccessGrant{{Name: "staff", Mode: "write"}}))
	})

	It("keeps the first grant for a group named twice, ignoring case", func() {
		m, err := projects.ParseManifest(manifestWithGroups(`[{"name": "Staff", "mode": "read"}, {"name": "staff", "mode": "write"}]`))
		Expect(err).ToNot(HaveOccurred())
		Expect(m.Access.Groups).To(Equal([]projects.AccessGrant{{Name: "staff", Mode: "read"}}))
	})

	It("rejects an empty group name", func() {
		_, err := projects.ParseManifest(manifestWithGroups(`[{"name": "   ", "mode": "read"}]`))
		Expect(err).To(MatchError(ContainSubstring("access.groups.name is empty")))
	})

	It("rejects a control character in a group name", func() {
		_, err := projects.ParseManifest(manifestWithGroups(`[{"name": "dev\nops", "mode": "read"}]`))
		Expect(err).To(MatchError(ContainSubstring("access.groups.name is invalid")))
	})

	It("rejects a mode other than read or write", func() {
		_, err := projects.ParseManifest(manifestWithGroups(`[{"name": "developer", "mode": "admin"}]`))
		Expect(err).To(MatchError(ContainSubstring("access.groups.mode must be read or write")))
	})

	It("rejects more than 64 groups", func() {
		var parts []string
		for i := 0; i < 65; i++ {
			parts = append(parts, fmt.Sprintf(`{"name": "group-%d"}`, i))
		}
		_, err := projects.ParseManifest(manifestWithGroups("[" + strings.Join(parts, ",") + "]"))
		Expect(err).To(MatchError(ContainSubstring("access.groups has more than 64 entries")))
	})
})
