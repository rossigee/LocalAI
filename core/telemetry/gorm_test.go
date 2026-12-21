package telemetry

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
	"go.opentelemetry.io/otel/trace"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type gormTestRow struct {
	ID   uint `gorm:"primaryKey"`
	Name string
}

func setupGORMTrace(t *testing.T) (*gorm.DB, *tracetest.SpanRecorder) {
	t.Helper()
	sr := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(sr))
	prev := otel.GetTracerProvider()
	otel.SetTracerProvider(tp)
	t.Cleanup(func() {
		otel.SetTracerProvider(prev)
		_ = tp.Shutdown(context.Background())
	})

	db, err := sqlitedb.Open(filepath.Join(t.TempDir(), "trace.db"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	if err := db.AutoMigrate(&gormTestRow{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if err := db.Use(GORMPlugin()); err != nil {
		t.Fatalf("register plugin: %v", err)
	}
	return db, sr
}

func spanNamed(t *testing.T, spans []sdktrace.ReadOnlySpan, name string) sdktrace.ReadOnlySpan {
	t.Helper()
	for _, s := range spans {
		if s.Name() == name {
			return s
		}
	}
	names := make([]string, 0, len(spans))
	for _, s := range spans {
		names = append(names, s.Name())
	}
	t.Fatalf("no span %q; recorded %v", name, names)
	return nil
}

func TestGORMPluginChildSpanOfRequest(t *testing.T) {
	db, sr := setupGORMTrace(t)

	ctx, request := Tracer().Start(context.Background(), "GET /api/test", trace.WithSpanKind(trace.SpanKindServer))
	if err := db.WithContext(ctx).Create(&gormTestRow{Name: "alice"}).Error; err != nil {
		t.Fatalf("create: %v", err)
	}
	request.End()

	spans := sr.Ended()
	dbSpan := spanNamed(t, spans, "db create gorm_test_rows")
	reqSpan := spanNamed(t, spans, "GET /api/test")

	if dbSpan.Parent().SpanID() != reqSpan.SpanContext().SpanID() {
		t.Errorf("db span parent = %s, want request span %s", dbSpan.Parent().SpanID(), reqSpan.SpanContext().SpanID())
	}
	if dbSpan.SpanKind() != trace.SpanKindClient {
		t.Errorf("db span kind = %v, want client", dbSpan.SpanKind())
	}
	if dbSpan.Status().Code == codes.Error {
		t.Errorf("successful create marked as error: %q", dbSpan.Status().Description)
	}
}

func TestGORMPluginRecordsNoSQLOrMessages(t *testing.T) {
	db, sr := setupGORMTrace(t)

	secret := "personal-payload-xyz"
	if err := db.WithContext(context.Background()).Create(&gormTestRow{Name: secret}).Error; err != nil {
		t.Fatalf("create: %v", err)
	}
	for _, s := range sr.Ended() {
		for _, kv := range s.Attributes() {
			if strings.Contains(kv.Value.Emit(), secret) {
				t.Errorf("span %q attribute %s carries bound value", s.Name(), kv.Key)
			}
		}
		if strings.Contains(s.Name(), secret) {
			t.Errorf("span name carries bound value: %q", s.Name())
		}
	}
}

func TestGORMPluginRecordNotFoundIsNotError(t *testing.T) {
	db, sr := setupGORMTrace(t)

	var row gormTestRow
	err := db.WithContext(context.Background()).First(&row, 9999).Error
	if err == nil {
		t.Fatal("expected record not found")
	}
	span := spanNamed(t, sr.Ended(), "db select gorm_test_rows")
	if span.Status().Code == codes.Error {
		t.Errorf("record not found marked as error: %q", span.Status().Description)
	}
}

func TestGORMPluginErrorRecordsTypeOnly(t *testing.T) {
	db, sr := setupGORMTrace(t)

	// Querying a table that does not exist fails at the database.
	type missing struct {
		ID uint `gorm:"primaryKey"`
	}
	err := db.WithContext(context.Background()).Table("no_such_table").Find(&missing{}).Error
	if err == nil {
		t.Fatal("expected a database error")
	}
	span := spanNamed(t, sr.Ended(), "db select no_such_table")
	if span.Status().Code != codes.Error {
		t.Errorf("failed query not marked as error")
	}
	if strings.Contains(span.Status().Description, "no such table") {
		t.Errorf("status carries the error message: %q", span.Status().Description)
	}
	var typ string
	for _, kv := range span.Attributes() {
		if kv.Key == attribute.Key("error.type") {
			typ = kv.Value.AsString()
		}
	}
	if typ == "" {
		t.Errorf("error.type attribute missing")
	}
}

func TestGORMPluginDoesNotEndCallerSpan(t *testing.T) {
	db, sr := setupGORMTrace(t)

	// A caller span in the context must survive the database call unended.
	ctx, caller := Tracer().Start(context.Background(), "caller")
	if err := db.WithContext(ctx).Create(&gormTestRow{Name: "bob"}).Error; err != nil {
		t.Fatalf("create: %v", err)
	}
	for _, s := range sr.Ended() {
		if s.Name() == "caller" {
			t.Fatal("plugin ended the caller's span")
		}
	}
	caller.End()
}
