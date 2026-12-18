// Copyright AGNTCY Contributors (https://github.com/agntcy)
// SPDX-License-Identifier: Apache-2.0

package slimexporter

import (
	"strings"
	"testing"

	"go.opentelemetry.io/collector/pdata/plog"
	"go.opentelemetry.io/collector/pdata/pmetric"
	"go.opentelemetry.io/collector/pdata/ptrace"
)

func newTestTraces(resources, spans int, payload string) ptrace.Traces {
	td := ptrace.NewTraces()
	for r := 0; r < resources; r++ {
		rs := td.ResourceSpans().AppendEmpty()
		rs.Resource().Attributes().PutInt("res", int64(r))
		ss := rs.ScopeSpans().AppendEmpty()
		ss.Scope().SetName("scope")
		for s := 0; s < spans; s++ {
			sp := ss.Spans().AppendEmpty()
			sp.SetName("span")
			sp.Attributes().PutStr("payload", payload)
		}
	}
	return td
}

func TestSplitTraces(t *testing.T) {
	td := newTestTraces(3, 5, "x")
	a, b, ok := splitTraces(td)
	if !ok {
		t.Fatal("expected split")
	}
	if a.SpanCount() == 0 || b.SpanCount() == 0 {
		t.Fatalf("halves must be non-empty: %d/%d", a.SpanCount(), b.SpanCount())
	}
	if a.SpanCount()+b.SpanCount() != td.SpanCount() {
		t.Fatalf("spans lost: %d+%d != %d", a.SpanCount(), b.SpanCount(), td.SpanCount())
	}
	if td.SpanCount() != 15 {
		t.Fatal("input must not be modified")
	}
	// resource attributes are preserved on both halves
	if _, found := b.ResourceSpans().At(0).Resource().Attributes().Get("res"); !found {
		t.Fatal("resource lost")
	}

	if _, _, ok := splitTraces(newTestTraces(1, 1, "x")); ok {
		t.Fatal("single span must not split")
	}
}

func TestSplitMetricsAndLogs(t *testing.T) {
	md := pmetric.NewMetrics()
	sm := md.ResourceMetrics().AppendEmpty().ScopeMetrics().AppendEmpty()
	for i := 0; i < 5; i++ {
		sm.Metrics().AppendEmpty().SetName("m")
	}
	a, b, ok := splitMetrics(md)
	if !ok || a.MetricCount()+b.MetricCount() != 5 || a.MetricCount() == 0 || b.MetricCount() == 0 {
		t.Fatalf("bad metrics split ok=%v %d/%d", ok, a.MetricCount(), b.MetricCount())
	}
	one := pmetric.NewMetrics()
	one.ResourceMetrics().AppendEmpty().ScopeMetrics().AppendEmpty().Metrics().AppendEmpty()
	if _, _, ok := splitMetrics(one); ok {
		t.Fatal("single metric must not split")
	}

	ld := plog.NewLogs()
	sl := ld.ResourceLogs().AppendEmpty().ScopeLogs().AppendEmpty()
	for i := 0; i < 5; i++ {
		sl.LogRecords().AppendEmpty().Body().SetStr("l")
	}
	la, lb, ok := splitLogs(ld)
	if !ok || la.LogRecordCount()+lb.LogRecordCount() != 5 || la.LogRecordCount() == 0 || lb.LogRecordCount() == 0 {
		t.Fatalf("bad logs split ok=%v %d/%d", ok, la.LogRecordCount(), lb.LogRecordCount())
	}
	oneLog := plog.NewLogs()
	oneLog.ResourceLogs().AppendEmpty().ScopeLogs().AppendEmpty().LogRecords().AppendEmpty()
	if _, _, ok := splitLogs(oneLog); ok {
		t.Fatal("single log must not split")
	}
}

// pushBounded must never hand a message above the limit to the publisher.
func TestPushBounded_NeverExceedsLimit(t *testing.T) {
	const limit = 10 * 1024
	td := newTestTraces(4, 50, strings.Repeat("a", 500)) // ~100 KB total

	var sizes []int
	ops := tracesOps
	pub := func(msg []byte) { sizes = append(sizes, len(msg)) }
	// wrap marshal to observe sizes of messages that reach publishing
	e := &slimExporter{config: &Config{MaxMessageSize: limit}}
	err := pushBoundedWith(t.Context(), e, td, ops, func(b []byte) error { pub(b); return nil })
	if err != nil {
		t.Fatal(err)
	}
	if len(sizes) < 2 {
		t.Fatalf("expected split into several messages, got %d", len(sizes))
	}
	for _, s := range sizes {
		if s > limit {
			t.Fatalf("published %d bytes > limit %d", s, limit)
		}
	}
}

func TestPushBounded_UnsplittableItemRejected(t *testing.T) {
	td := newTestTraces(1, 1, strings.Repeat("a", 5000))
	e := &slimExporter{config: &Config{MaxMessageSize: 1024}}
	called := false
	err := pushBoundedWith(t.Context(), e, td, tracesOps, func([]byte) error { called = true; return nil })
	if err == nil || called {
		t.Fatalf("expected error and no publish, err=%v called=%v", err, called)
	}
}

func TestPushBounded_NoLimit(t *testing.T) {
	td := newTestTraces(2, 10, strings.Repeat("a", 500))
	e := &slimExporter{config: &Config{}}
	n := 0
	if err := pushBoundedWith(t.Context(), e, td, tracesOps, func([]byte) error { n++; return nil }); err != nil || n != 1 {
		t.Fatalf("err=%v n=%d", err, n)
	}
}
