package nibharness

import (
	"encoding/json"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("normalizeObjectSchemas", func() {
	DescribeTable("adds an empty required array to every object schema",
		func(in, want string) {
			var node map[string]any
			Expect(json.Unmarshal([]byte(in), &node)).To(Succeed())
			got, err := json.Marshal(normalizeObjectSchemas(node))
			Expect(err).ToNot(HaveOccurred())
			var gotN, wantN any
			Expect(json.Unmarshal(got, &gotN)).To(Succeed())
			Expect(json.Unmarshal([]byte(want), &wantN)).To(Succeed())
			Expect(gotN).To(Equal(wantN))
		},
		Entry("missing required on object with properties gains empty array",
			`{"type":"object","properties":{"id":{"type":"string"}}}`,
			`{"type":"object","properties":{"id":{"type":"string"}},"required":[]}`),
		Entry("bare object gains empty required",
			`{"type":"object","properties":{}}`,
			`{"type":"object","properties":{},"required":[]}`),
		Entry("existing required is kept",
			`{"type":"object","properties":{"a":{"type":"string"}},"required":["a"]}`,
			`{"type":"object","properties":{"a":{"type":"string"}},"required":["a"]}`),
		Entry("null required becomes empty array",
			`{"type":"object","properties":{},"required":null}`,
			`{"type":"object","properties":{},"required":[]}`),
		Entry("nested objects are normalized",
			`{"type":"object","properties":{"cfg":{"type":"object","properties":{"x":{"type":"string"}}}},"required":["cfg"]}`,
			`{"type":"object","properties":{"cfg":{"type":"object","properties":{"x":{"type":"string"}},"required":[]}},"required":["cfg"]}`),
		Entry("non-object schemas are untouched apart from object children",
			`{"type":"array","items":{"type":"object","properties":{"q":{"type":"string"}}}}`,
			`{"type":"array","items":{"type":"object","properties":{"q":{"type":"string"}},"required":[]}}`),
	)
})
