// SPDX-License-Identifier: MIT
package addons

import (
	"context"
	"os"
	"path/filepath"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Owner lock", func() {
	var guard OwnerGuard

	BeforeEach(func() {
		root := filepath.Join(GinkgoT().TempDir(), "addons")
		Expect(os.MkdirAll(root, 0700)).To(Succeed())
		guard = OwnerGuard{Config: OwnerConfig{InstanceID: "owner", OwnerID: "owner", OwnerAddress: "https://owner.example.invalid", StorageID: "local", Root: root}}
	})

	It("waits for a previous holder to release it", func() {
		release, err := guard.Acquire(context.Background())
		Expect(err).NotTo(HaveOccurred())

		type result struct {
			release func() error
			err     error
		}
		acquired := make(chan result, 1)
		go func() {
			r, e := guard.Acquire(context.Background())
			acquired <- result{r, e}
		}()
		Consistently(acquired, 2*ownerAcquireRetry).ShouldNot(Receive())
		Expect(release()).To(Succeed())

		var got result
		Eventually(acquired, 5*time.Second).Should(Receive(&got))
		Expect(got.err).NotTo(HaveOccurred())
		Expect(got.release()).To(Succeed())
	})

	It("reports a busy lock when the caller stops waiting", func() {
		release, err := guard.Acquire(context.Background())
		Expect(err).NotTo(HaveOccurred())
		defer func() { Expect(release()).To(Succeed()) }()

		ctx, cancel := context.WithTimeout(context.Background(), ownerAcquireRetry/2)
		defer cancel()
		_, err = guard.Acquire(ctx)
		Expect(err).To(MatchError(ErrOwnerBusy))
		Expect(err).To(MatchError(context.DeadlineExceeded))
	})
})
