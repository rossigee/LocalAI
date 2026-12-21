package telemetry

import (
	"context"
	"errors"
	"fmt"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
	"gorm.io/gorm"
)

// GORMPlugin returns a GORM plugin that wraps each database call in a client
// span. The span is a child of the span carried by the statement's context, so
// a query made while serving a request appears under that request's server span.
//
// Spans carry the operation, the table and the outcome only. The SQL text and
// the bound values are left out, because they can carry request content, and
// error messages are left out for the same reason: only the error's type is
// recorded.
func GORMPlugin() gorm.Plugin { return gormTracePlugin{} }

type gormTracePlugin struct{}

func (gormTracePlugin) Name() string { return "localai:telemetry" }

func (gormTracePlugin) Initialize(db *gorm.DB) error {
	cb := db.Callback()
	if err := cb.Create().Before("gorm:create").Register("localai:trace_before_create", gormStartSpan("create")); err != nil {
		return err
	}
	if err := cb.Create().After("gorm:create").Register("localai:trace_after_create", gormEndSpan); err != nil {
		return err
	}
	if err := cb.Query().Before("gorm:query").Register("localai:trace_before_query", gormStartSpan("select")); err != nil {
		return err
	}
	if err := cb.Query().After("gorm:query").Register("localai:trace_after_query", gormEndSpan); err != nil {
		return err
	}
	if err := cb.Update().Before("gorm:update").Register("localai:trace_before_update", gormStartSpan("update")); err != nil {
		return err
	}
	if err := cb.Update().After("gorm:update").Register("localai:trace_after_update", gormEndSpan); err != nil {
		return err
	}
	if err := cb.Delete().Before("gorm:delete").Register("localai:trace_before_delete", gormStartSpan("delete")); err != nil {
		return err
	}
	if err := cb.Delete().After("gorm:delete").Register("localai:trace_after_delete", gormEndSpan); err != nil {
		return err
	}
	if err := cb.Row().Before("gorm:row").Register("localai:trace_before_row", gormStartSpan("select")); err != nil {
		return err
	}
	if err := cb.Row().After("gorm:row").Register("localai:trace_after_row", gormEndSpan); err != nil {
		return err
	}
	if err := cb.Raw().Before("gorm:raw").Register("localai:trace_before_raw", gormStartSpan("raw")); err != nil {
		return err
	}
	return cb.Raw().After("gorm:raw").Register("localai:trace_after_raw", gormEndSpan)
}

// gormSpanKey keys the span started for a statement in its Settings, so the
// after-callback ends only that span and never a span the caller already had.
type gormSpanKey struct{}

// gormStartSpan starts the span for one database call. The span goes into the
// statement's context for the query and into its Settings for the after-callback.
func gormStartSpan(op string) func(*gorm.DB) {
	return func(tx *gorm.DB) {
		parent := tx.Statement.Context
		if parent == nil {
			parent = context.Background()
		}
		ctx, span := Tracer().Start(parent, "db "+op+" "+tx.Statement.Table,
			trace.WithSpanKind(trace.SpanKindClient),
			trace.WithAttributes(
				attribute.String("db.system", "postgresql"),
				attribute.String("db.operation.name", op),
				attribute.String("db.collection.name", tx.Statement.Table),
			),
		)
		tx.Statement.Context = ctx
		tx.Statement.Settings.Store(gormSpanKey{}, span)
	}
}

// gormEndSpan ends the span started by gormStartSpan and records the outcome.
// A record that was not found is a normal result, so it is not an error.
func gormEndSpan(tx *gorm.DB) {
	v, ok := tx.Statement.Settings.LoadAndDelete(gormSpanKey{})
	if !ok {
		return
	}
	span, ok := v.(trace.Span)
	if !ok {
		return
	}
	if err := tx.Error; err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		span.SetStatus(codes.Error, "database error")
		span.SetAttributes(attribute.String("error.type", fmt.Sprintf("%T", err)))
	}
	span.End()
}
