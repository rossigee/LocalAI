//go:build auth

package auth

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("normalizeOIDCGroups", func() {
	It("returns nil for nil input", func() {
		Expect(normalizeOIDCGroups(nil)).To(BeNil())
	})

	It("returns nil for empty/whitespace-only strings", func() {
		Expect(normalizeOIDCGroups("")).To(BeNil())
		Expect(normalizeOIDCGroups("   ")).To(BeNil())
	})

	It("handles a single string", func() {
		Expect(normalizeOIDCGroups("admins")).To(Equal([]string{"admins"}))
	})

	It("handles a []string", func() {
		Expect(normalizeOIDCGroups([]string{"b", "a"})).To(Equal([]string{"a", "b"}))
	})

	It("handles a []any of strings", func() {
		Expect(normalizeOIDCGroups([]any{"b", "a", 42, ""})).To(Equal([]string{"a", "b"}))
	})

	It("deduplicates and trims", func() {
		Expect(normalizeOIDCGroups([]any{" a ", "a", "b"})).To(Equal([]string{"a", "b"}))
	})

	It("returns nil for unsupported types", func() {
		Expect(normalizeOIDCGroups(42)).To(BeNil())
		Expect(normalizeOIDCGroups(map[string]any{"x": "y"})).To(BeNil())
	})
})
