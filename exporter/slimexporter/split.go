// Copyright AGNTCY Contributors (https://github.com/agntcy)
// SPDX-License-Identifier: Apache-2.0

package slimexporter

import (
	"context"
	"fmt"

	"go.opentelemetry.io/collector/pdata/plog"
	"go.opentelemetry.io/collector/pdata/pmetric"
	"go.opentelemetry.io/collector/pdata/ptrace"
	"go.uber.org/zap"

	slimcommon "github.com/agntcy/slim-otel/internal/slim"
)

// signalOps bundles the signal-specific operations needed to publish a batch
// while honoring Config.MaxMessageSize.
type signalOps[T any] struct {
	name    string
	marshal func(T) ([]byte, error)
	// split divides data in two non-empty halves. It returns false when data
	// holds a single item and cannot be split further.
	split func(T) (T, T, bool)
}

var tracesOps = signalOps[ptrace.Traces]{
	name: "traces",
	marshal: func(td ptrace.Traces) ([]byte, error) {
		return (&ptrace.ProtoMarshaler{}).MarshalTraces(td)
	},
	split: splitTraces,
}

var metricsOps = signalOps[pmetric.Metrics]{
	name: "metrics",
	marshal: func(md pmetric.Metrics) ([]byte, error) {
		return (&pmetric.ProtoMarshaler{}).MarshalMetrics(md)
	},
	split: splitMetrics,
}

var logsOps = signalOps[plog.Logs]{
	name: "logs",
	marshal: func(ld plog.Logs) ([]byte, error) {
		return (&plog.ProtoMarshaler{}).MarshalLogs(ld)
	},
	split: splitLogs,
}

// pushBounded marshals data and publishes it. When the serialized message is
// larger than Config.MaxMessageSize, data is split in halves and each half is
// published separately (recursively). An item that alone exceeds the limit is
// rejected with an error: no message above the limit is ever published.
func pushBounded[T any](ctx context.Context, e *slimExporter, data T, ops signalOps[T]) error {
	return pushBoundedWith(ctx, e, data, ops, func(msg []byte) error { return e.publishData(ctx, msg) })
}

// pushBoundedWith is pushBounded with an injectable publish function.
func pushBoundedWith[T any](
	ctx context.Context,
	e *slimExporter,
	data T,
	ops signalOps[T],
	publish func([]byte) error,
) error {
	logger := slimcommon.LoggerFromContextOrDefault(ctx)

	message, err := ops.marshal(data)
	if err != nil {
		logger.Error("Failed to marshal to OTLP format", zap.String("signal", ops.name), zap.Error(err))
		return err
	}

	limit := e.config.MaxMessageSize
	if limit == 0 || uint64(len(message)) <= limit {
		return publish(message)
	}

	first, second, ok := ops.split(data)
	if !ok {
		return fmt.Errorf("%s message of %d bytes exceeds max-message-size (%d bytes) and cannot be split further",
			ops.name, len(message), limit)
	}

	logger.Debug("Splitting oversized message",
		zap.String("signal", ops.name),
		zap.Int("size", len(message)),
		zap.Uint64("max_message_size", limit))

	if err := pushBoundedWith(ctx, e, first, ops, publish); err != nil {
		return err
	}
	return pushBoundedWith(ctx, e, second, ops, publish)
}

// splitTraces splits td in two halves by span count.
func splitTraces(td ptrace.Traces) (ptrace.Traces, ptrace.Traces, bool) {
	n := td.SpanCount()
	if n < 2 {
		return td, td, false
	}
	half := n / 2
	first, second := ptrace.NewTraces(), ptrace.NewTraces()
	td.CopyTo(first)
	td.CopyTo(second)
	keepSpans(first, 0, half)
	keepSpans(second, half, n)
	return first, second, true
}

// keepSpans keeps only the spans whose index (in traversal order) is in
// [from, to), and drops scopes and resources left empty.
func keepSpans(td ptrace.Traces, from, to int) {
	i := 0
	td.ResourceSpans().RemoveIf(func(rs ptrace.ResourceSpans) bool {
		rs.ScopeSpans().RemoveIf(func(ss ptrace.ScopeSpans) bool {
			ss.Spans().RemoveIf(func(ptrace.Span) bool {
				idx := i
				i++
				return idx < from || idx >= to
			})
			return ss.Spans().Len() == 0
		})
		return rs.ScopeSpans().Len() == 0
	})
}

// splitMetrics splits md in two halves by metric count. A single metric is
// never divided, so one metric with a huge number of data points is not
// splittable.
func splitMetrics(md pmetric.Metrics) (pmetric.Metrics, pmetric.Metrics, bool) {
	n := md.MetricCount()
	if n < 2 {
		return md, md, false
	}
	half := n / 2
	first, second := pmetric.NewMetrics(), pmetric.NewMetrics()
	md.CopyTo(first)
	md.CopyTo(second)
	keepMetrics(first, 0, half)
	keepMetrics(second, half, n)
	return first, second, true
}

func keepMetrics(md pmetric.Metrics, from, to int) {
	i := 0
	md.ResourceMetrics().RemoveIf(func(rm pmetric.ResourceMetrics) bool {
		rm.ScopeMetrics().RemoveIf(func(sm pmetric.ScopeMetrics) bool {
			sm.Metrics().RemoveIf(func(pmetric.Metric) bool {
				idx := i
				i++
				return idx < from || idx >= to
			})
			return sm.Metrics().Len() == 0
		})
		return rm.ScopeMetrics().Len() == 0
	})
}

// splitLogs splits ld in two halves by log record count.
func splitLogs(ld plog.Logs) (plog.Logs, plog.Logs, bool) {
	n := ld.LogRecordCount()
	if n < 2 {
		return ld, ld, false
	}
	half := n / 2
	first, second := plog.NewLogs(), plog.NewLogs()
	ld.CopyTo(first)
	ld.CopyTo(second)
	keepLogs(first, 0, half)
	keepLogs(second, half, n)
	return first, second, true
}

func keepLogs(ld plog.Logs, from, to int) {
	i := 0
	ld.ResourceLogs().RemoveIf(func(rl plog.ResourceLogs) bool {
		rl.ScopeLogs().RemoveIf(func(sl plog.ScopeLogs) bool {
			sl.LogRecords().RemoveIf(func(plog.LogRecord) bool {
				idx := i
				i++
				return idx < from || idx >= to
			})
			return sl.LogRecords().Len() == 0
		})
		return rl.ScopeLogs().Len() == 0
	})
}
