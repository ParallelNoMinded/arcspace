package llmlog

import (
	"context"
	"testing"
)

type captureSink struct{ calls []Call }

func (s *captureSink) Record(c Call) { s.calls = append(s.calls, c) }

func TestRecordContextAttribution(t *testing.T) {
	sink := &captureSink{}
	SetSink(sink)
	defer SetSink(nil)

	// A request sets the user; the job it starts adds project and run.
	ctx := WithAttribution(context.Background(), Attribution{User: "a@raft.ru"})
	ctx = WithAttribution(ctx, Attribution{ProjectID: "p1", JobID: "j1"})
	RecordContext(ctx, Call{Model: "m"})
	// A field set on the call wins over the context.
	RecordContext(ctx, Call{Model: "m", ProjectID: "p2"})
	// No attribution: the call is recorded unattributed.
	RecordContext(context.Background(), Call{Model: "m"})

	if len(sink.calls) != 3 {
		t.Fatalf("calls: %d", len(sink.calls))
	}
	if c := sink.calls[0]; c.User != "a@raft.ru" || c.ProjectID != "p1" || c.JobID != "j1" {
		t.Fatalf("attributed: %+v", c)
	}
	if c := sink.calls[1]; c.ProjectID != "p2" || c.User != "a@raft.ru" {
		t.Fatalf("call field wins: %+v", c)
	}
	if c := sink.calls[2]; c.User != "" || c.ProjectID != "" || c.JobID != "" {
		t.Fatalf("unattributed: %+v", c)
	}
}
