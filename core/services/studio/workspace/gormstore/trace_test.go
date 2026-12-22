package gormstore

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mudler/LocalAI/pkg/sqlitedb"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func setupWorkspaceTrace(t *testing.T) (*conn, *tracetest.SpanRecorder) {
	t.Helper()
	sr := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(sr))
	prev := otel.GetTracerProvider()
	otel.SetTracerProvider(tp)
	t.Cleanup(func() {
		otel.SetTracerProvider(prev)
		_ = tp.Shutdown(context.Background())
	})
	gdb, err := sqlitedb.Open(filepath.Join(t.TempDir(), "ws.db"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	raw, err := gdb.DB()
	if err != nil {
		t.Fatalf("raw handle: %v", err)
	}
	return &conn{DB: raw, d: sqliteDialect}, sr
}

func attrOf(s sdktrace.ReadOnlySpan, key string) (attribute.Value, bool) {
	for _, a := range s.Attributes() {
		if string(a.Key) == key {
			return a.Value, true
		}
	}
	return attribute.Value{}, false
}

func TestWorkspaceQueriesAreChildSpansOfTheRequest(t *testing.T) {
	c, sr := setupWorkspaceTrace(t)
	ctx, parent := otel.Tracer("test").Start(context.Background(), "GET /api/chats/pages")

	if _, err := c.ExecContext(ctx, "CREATE TABLE t (id INTEGER, secret TEXT)"); err != nil {
		t.Fatalf("exec: %v", err)
	}
	if _, err := c.ExecContext(ctx, "INSERT INTO t (id, secret) VALUES (?, ?)", 7, "hunter2"); err != nil {
		t.Fatalf("insert: %v", err)
	}
	var got string
	if err := c.QueryRowContext(ctx, "SELECT secret FROM t WHERE id = ?", 7).Scan(&got); err != nil {
		t.Fatalf("row: %v", err)
	}
	rows, err := c.QueryContext(ctx, "SELECT id FROM t")
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	rows.Close()

	parent.End()
	spans := sr.Ended()
	byName := map[string]sdktrace.ReadOnlySpan{}
	for _, s := range spans {
		byName[s.Name()] = s
	}
	for _, name := range []string{"db create workspace", "db insert workspace", "db select workspace"} {
		s, ok := byName[name]
		if !ok {
			t.Fatalf("no span %q; recorded %d spans", name, len(spans))
		}
		if s.Parent().SpanID() != parent.SpanContext().SpanID() {
			t.Errorf("%s is not a child of the request span", name)
		}
		if s.SpanKind().String() != "client" {
			t.Errorf("%s kind = %s, want client", name, s.SpanKind())
		}
	}
	if got != "hunter2" {
		t.Fatalf("scanned %q", got)
	}
}

func TestWorkspaceSpansRecordNoSQLOrValues(t *testing.T) {
	c, sr := setupWorkspaceTrace(t)
	ctx := context.Background()
	if _, err := c.ExecContext(ctx, "CREATE TABLE t (secret TEXT)"); err != nil {
		t.Fatalf("exec: %v", err)
	}
	if _, err := c.ExecContext(ctx, "INSERT INTO t (secret) VALUES (?)", "hunter2"); err != nil {
		t.Fatalf("insert: %v", err)
	}
	for _, s := range sr.Ended() {
		for _, a := range s.Attributes() {
			if strings.Contains(a.Value.Emit(), "hunter2") || strings.Contains(a.Value.Emit(), "CREATE TABLE") {
				t.Errorf("span %q carries request content in %s", s.Name(), a.Key)
			}
		}
	}
}

func TestWorkspaceFailedQueryRecordsErrorTypeOnly(t *testing.T) {
	c, sr := setupWorkspaceTrace(t)
	if _, err := c.ExecContext(context.Background(), "SELECT * FROM missing_table"); err == nil {
		t.Fatal("expected an error for a missing table")
	}
	spans := sr.Ended()
	if len(spans) != 1 {
		t.Fatalf("want 1 span, got %d", len(spans))
	}
	s := spans[0]
	if s.Status().Code != codes.Error {
		t.Errorf("status = %v, want error", s.Status().Code)
	}
	v, ok := attrOf(s, "error.type")
	if !ok || v.AsString() == "" {
		t.Errorf("error.type missing")
	}
	if strings.Contains(s.Status().Description, "missing_table") {
		t.Errorf("status description carries the error message")
	}
}
