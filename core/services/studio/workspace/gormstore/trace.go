package gormstore

import (
	"context"
	"fmt"
	"strings"

	"github.com/mudler/LocalAI/core/telemetry"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

// traceQuery starts a client span for one workspace database call. The span is
// a child of the span carried by ctx, so the call shows under the request that
// made it. Like the GORM plugin, it records the operation and the outcome only:
// not the SQL text, the bound values or the error message.
//
// The returned func ends the span and records err's type when err is not nil.
func traceQuery(ctx context.Context, d dialect, q string) (context.Context, func(error)) {
	ctx, span := telemetry.Tracer().Start(ctx, "db "+queryVerb(q)+" workspace",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", d.name),
			attribute.String("db.operation.name", queryVerb(q)),
			attribute.String("db.collection.name", "workspace"),
		),
	)
	return ctx, func(err error) {
		if err != nil {
			span.SetStatus(codes.Error, "database error")
			span.SetAttributes(attribute.String("error.type", fmt.Sprintf("%T", err)))
		}
		span.End()
	}
}

// queryVerb returns the first keyword of a statement in lower case, such as
// "select" or "insert". It is the only part of the SQL text a span carries.
func queryVerb(q string) string {
	f := strings.Fields(q)
	if len(f) == 0 {
		return "query"
	}
	return strings.ToLower(f[0])
}
