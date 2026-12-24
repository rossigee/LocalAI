package auth

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("normalizeOIDCGroups", func() {
	It("returns nil when the claim is absent", func() {
		Expect(normalizeOIDCGroups(nil)).To(BeNil())
	})

	It("returns nil for an unsupported claim type", func() {
		Expect(normalizeOIDCGroups(42)).To(BeNil())
		Expect(normalizeOIDCGroups(map[string]any{"a": "b"})).To(BeNil())
	})

	It("returns nil for an empty string claim", func() {
		Expect(normalizeOIDCGroups("")).To(BeNil())
	})

	It("wraps a single string claim as one group", func() {
		Expect(normalizeOIDCGroups("developer")).To(Equal([]string{"developer"}))
	})

	It("keeps the strings of a []string claim", func() {
		Expect(normalizeOIDCGroups([]string{"admin", "developer"})).To(Equal([]string{"admin", "developer"}))
	})

	It("keeps only the string elements of a []any claim", func() {
		Expect(normalizeOIDCGroups([]any{"admin", 7, nil, "developer"})).To(Equal([]string{"admin", "developer"}))
	})

	It("trims whitespace and drops blank names", func() {
		Expect(normalizeOIDCGroups([]any{"  developer  ", "   ", ""})).To(Equal([]string{"developer"}))
	})

	It("removes duplicates and sorts the names", func() {
		Expect(normalizeOIDCGroups([]any{"developer", "admin", "developer"})).To(Equal([]string{"admin", "developer"}))
	})

	It("lowercases names, so names that differ only in case are one group", func() {
		// Project grants match group names case-insensitively; the manifest
		// side is lowercased too, so both sides agree.
		Expect(normalizeOIDCGroups([]any{"Developer", "developer"})).To(Equal([]string{"developer"}))
		Expect(normalizeOIDCGroups("Staff")).To(Equal([]string{"staff"}))
	})
})
