package gormstore

import (
	"context"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/mudler/LocalAI/pkg/sqlitedb"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func attrOf(s sdktrace.ReadOnlySpan, key string) (attribute.Value, bool) {
	for _, a := range s.Attributes() {
		if string(a.Key) == key {
			return a.Value, true
		}
	}
	return attribute.Value{}, false
}

var _ = Describe("workspace query spans", func() {
	var (
		c  *conn
		sr *tracetest.SpanRecorder
	)

	BeforeEach(func() {
		sr = tracetest.NewSpanRecorder()
		tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(sr))
		prev := otel.GetTracerProvider()
		otel.SetTracerProvider(tp)
		DeferCleanup(func() {
			otel.SetTracerProvider(prev)
			Expect(tp.Shutdown(context.Background())).To(Succeed())
		})
		gdb, err := sqlitedb.Open(filepath.Join(GinkgoT().TempDir(), "ws.db"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
		Expect(err).NotTo(HaveOccurred())
		raw, err := gdb.DB()
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(raw.Close)
		c = &conn{DB: raw, d: sqliteDialect}
	})

	It("are children of the request span", func() {
		ctx, parent := otel.Tracer("test").Start(context.Background(), "GET /api/chats/pages")

		_, err := c.ExecContext(ctx, "CREATE TABLE t (id INTEGER, secret TEXT)")
		Expect(err).NotTo(HaveOccurred())
		_, err = c.ExecContext(ctx, "INSERT INTO t (id, secret) VALUES (?, ?)", 7, "hunter2")
		Expect(err).NotTo(HaveOccurred())
		var got string
		Expect(c.QueryRowContext(ctx, "SELECT secret FROM t WHERE id = ?", 7).Scan(&got)).To(Succeed())
		Expect(got).To(Equal("hunter2"))
		rows, err := c.QueryContext(ctx, "SELECT id FROM t")
		Expect(err).NotTo(HaveOccurred())
		Expect(rows.Close()).To(Succeed())

		parent.End()
		byName := map[string]sdktrace.ReadOnlySpan{}
		for _, s := range sr.Ended() {
			byName[s.Name()] = s
		}
		for _, name := range []string{"db create workspace", "db insert workspace", "db select workspace"} {
			Expect(byName).To(HaveKey(name))
			s := byName[name]
			Expect(s.Parent().SpanID()).To(Equal(parent.SpanContext().SpanID()), "%s is not a child of the request span", name)
			Expect(s.SpanKind().String()).To(Equal("client"), "kind of %s", name)
		}
	})

	It("record no SQL text or values", func() {
		ctx := context.Background()
		_, err := c.ExecContext(ctx, "CREATE TABLE t (secret TEXT)")
		Expect(err).NotTo(HaveOccurred())
		_, err = c.ExecContext(ctx, "INSERT INTO t (secret) VALUES (?)", "hunter2")
		Expect(err).NotTo(HaveOccurred())
		Expect(sr.Ended()).NotTo(BeEmpty())
		for _, s := range sr.Ended() {
			for _, a := range s.Attributes() {
				Expect(a.Value.Emit()).NotTo(Or(ContainSubstring("hunter2"), ContainSubstring("CREATE TABLE")),
					"span %q carries request content in %s", s.Name(), a.Key)
			}
		}
	})

	It("record only the error type of a failed query", func() {
		_, err := c.ExecContext(context.Background(), "SELECT * FROM missing_table")
		Expect(err).To(HaveOccurred())
		spans := sr.Ended()
		Expect(spans).To(HaveLen(1))
		s := spans[0]
		Expect(s.Status().Code).To(Equal(codes.Error))
		v, ok := attrOf(s, "error.type")
		Expect(ok).To(BeTrue(), "error.type missing")
		Expect(v.AsString()).NotTo(BeEmpty())
		Expect(s.Status().Description).NotTo(ContainSubstring("missing_table"))
	})
})
