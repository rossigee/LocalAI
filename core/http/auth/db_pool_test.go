//go:build auth

package auth_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/mudler/LocalAI/core/http/auth"
	"github.com/mudler/LocalAI/core/services/testutil"
)

var _ = Describe("InitDB connection pool", func() {
	DescribeTable("limits the open connections to PostgreSQL",
		func(want int, opts ...auth.Option) {
			_, dsn := testutil.SetupTestDBWithDSN()
			db, err := auth.InitDB(dsn, opts...)
			Expect(err).ToNot(HaveOccurred())
			pool, err := db.DB()
			Expect(err).ToNot(HaveOccurred())
			DeferCleanup(pool.Close)
			Expect(pool.Stats().MaxOpenConnections).To(Equal(want))
		},
		Entry("by default", auth.DefaultPostgresMaxConns),
		Entry("as configured", 7, auth.WithMaxConns(7)),
		Entry("keeping the default below one", auth.DefaultPostgresMaxConns, auth.WithMaxConns(0)),
	)
})
