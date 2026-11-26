package service

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	metricnoop "go.opentelemetry.io/otel/metric/noop"
	tracenoop "go.opentelemetry.io/otel/trace/noop"
	"lgtm/internal/runner"
	"lgtm/internal/telemetry"
)

type fakeRunner struct {
	result runner.Result
	err    error
}

func (f fakeRunner) Execute(_ context.Context, _ string) (runner.Result, error) {
	return f.result, f.err
}

type fakePublisher struct {
	calls          int
	source, output string
	err            error
}

func (p *fakePublisher) Publish(_ context.Context, source, output string) (string, string, error) {
	p.calls++
	p.source = source
	p.output = output
	return "directory", "http://gateway/ipfs/directory/", p.err
}
func newTestService(r Executor, p Publisher) *Service {
	meter := metricnoop.NewMeterProvider().Meter("test")
	count, _ := meter.Int64Counter("count")
	duration, _ := meter.Float64Histogram("duration")
	return New(r, p, &telemetry.Telemetry{Tracer: tracenoop.NewTracerProvider().Tracer("test"), Completed: count, Duration: duration}, slog.New(slog.NewTextHandler(io.Discard, nil)))
}
func TestFailureIsShared(t *testing.T) {
	p := &fakePublisher{}
	s := newTestService(fakeRunner{err: &runner.Failure{Stage: "compile", Kind: "compile", Message: "syntax error"}}, p)
	_, failure := s.Execute(context.Background(), "broken")
	if failure == nil || failure.Status != 422 || failure.CID != "directory" || p.calls != 1 || p.source != "broken" || p.output == "" {
		t.Fatalf("failure=%+v publisher=%+v", failure, p)
	}
}
func TestInfrastructureFailureIsNotShared(t *testing.T) {
	p := &fakePublisher{}
	s := newTestService(fakeRunner{err: &runner.Failure{Stage: "compile", Kind: "infrastructure", Message: "bwrap failed"}}, p)
	_, failure := s.Execute(context.Background(), "code")
	if failure == nil || failure.Status != 500 || p.calls != 0 {
		t.Fatalf("failure=%+v calls=%d", failure, p.calls)
	}
}
func TestIPFSFailureAfterExecution(t *testing.T) {
	p := &fakePublisher{err: errors.New("offline")}
	s := newTestService(fakeRunner{result: runner.Result{Stdout: "hello", CompileDuration: time.Millisecond}}, p)
	response, failure := s.Execute(context.Background(), "code")
	if failure == nil || failure.Status != 502 || response.Output != "hello" {
		t.Fatalf("response=%+v failure=%+v", response, failure)
	}
}

func TestBusyPool(t *testing.T) {
	p := &fakePublisher{}
	s := newTestService(fakeRunner{}, p)
	s.slots <- struct{}{}
	s.slots <- struct{}{}
	_, failure := s.Execute(context.Background(), "code")
	if failure == nil || failure.Status != 429 || p.calls != 0 {
		t.Fatalf("failure=%+v calls=%d", failure, p.calls)
	}
}
