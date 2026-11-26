package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"
	"lgtm/internal/runner"
	"lgtm/internal/telemetry"
)

type Executor interface {
	Execute(context.Context, string) (runner.Result, error)
}
type Publisher interface {
	Publish(context.Context, string, string) (string, string, error)
}
type Response struct {
	Output              string `json:"output"`
	Stderr              string `json:"stderr"`
	CID                 string `json:"cid,omitempty"`
	IPFSURL             string `json:"ipfs_url,omitempty"`
	CompileDurationMS   int64  `json:"compile_duration_ms"`
	ExecutionDurationMS int64  `json:"execution_duration_ms"`
	TraceID             string `json:"trace_id,omitempty"`
}
type Failure struct {
	ErrorCode string `json:"error"`
	Message   string `json:"message"`
	Details   string `json:"details,omitempty"`
	CID       string `json:"cid,omitempty"`
	IPFSURL   string `json:"ipfs_url,omitempty"`
	TraceID   string `json:"trace_id,omitempty"`
	Status    int    `json:"-"`
}

func (f *Failure) Error() string { return f.Message }

type Service struct {
	Runner    Executor
	IPFS      Publisher
	Telemetry *telemetry.Telemetry
	Logger    *slog.Logger
	slots     chan struct{}
}

func New(r Executor, p Publisher, t *telemetry.Telemetry, l *slog.Logger) *Service {
	return &Service{Runner: r, IPFS: p, Telemetry: t, Logger: l, slots: make(chan struct{}, 2)}
}

func (s *Service) Execute(ctx context.Context, source string) (Response, *Failure) {
	var response Response
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	default:
		return response, &Failure{Status: 429, ErrorCode: "busy", Message: "all execution slots are occupied"}
	}
	start := time.Now()
	hash := sha256.Sum256([]byte(source))
	ctx, span := s.Telemetry.Tracer.Start(ctx, "POST /api/v1/execute", trace.WithAttributes(attribute.String("code.sha256", hex.EncodeToString(hash[:]))))
	defer span.End()
	response.TraceID = span.SpanContext().TraceID().String()
	outcome := "success"
	defer func() {
		s.Telemetry.Completed.Add(ctx, 1, metric.WithAttributes(attribute.String("outcome", outcome)))
		s.Telemetry.Duration.Record(ctx, time.Since(start).Seconds(), metric.WithAttributes(attribute.String("outcome", outcome)))
		s.Logger.Info("execution completed", "trace_id", response.TraceID, "outcome", outcome)
	}()

	result, runErr := s.Runner.Execute(ctx, source)
	response.Output = result.Stdout
	response.Stderr = result.Stderr
	response.CompileDurationMS = result.CompileDuration.Milliseconds()
	response.ExecutionDurationMS = result.RunDuration.Milliseconds()
	var rf *runner.Failure
	if runErr != nil {
		errors.As(runErr, &rf)
	}
	if runErr != nil && (rf == nil || rf.Kind == "infrastructure") {
		outcome = "failed"
		markError(span, runErr)
		return response, &Failure{Status: 500, ErrorCode: "backend_error", Message: "execution infrastructure failed", TraceID: response.TraceID}
	}

	output := response.Output
	if response.Stderr != "" {
		output += response.Stderr
	}
	if runErr != nil {
		output += fmt.Sprintf("\nError: %s\n", runErr.Error())
	}
	ipfsCtx, ipfsSpan := s.Telemetry.Tracer.Start(ctx, "ipfs.upload")
	cid, url, uploadErr := s.IPFS.Publish(ipfsCtx, source, output)
	if uploadErr != nil {
		markError(ipfsSpan, uploadErr)
	}
	ipfsSpan.End()
	if uploadErr == nil {
		response.CID = cid
		response.IPFSURL = url
	}
	if runErr != nil {
		outcome = "failed"
		markError(span, runErr)
		details := runErr.Error()
		if result.Stderr != "" {
			details += "\n" + result.Stderr
		}
		failure := &Failure{Status: 422, ErrorCode: rf.Kind, Message: "Rust code failed", Details: details, CID: cid, IPFSURL: url, TraceID: response.TraceID}
		if uploadErr != nil {
			failure.Message = "Rust code failed; sharing also failed"
		}
		return response, failure
	}
	if uploadErr != nil {
		outcome = "failed"
		markError(span, uploadErr)
		return response, &Failure{Status: 502, ErrorCode: "ipfs_error", Message: "Code ran, but sharing through IPFS failed", TraceID: response.TraceID}
	}
	return response, nil
}

func markError(span trace.Span, err error) {
	span.RecordError(err)
	span.SetStatus(codes.Error, err.Error())
}
