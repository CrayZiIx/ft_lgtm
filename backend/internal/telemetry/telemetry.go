package telemetry

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/metric"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

type Telemetry struct {
	Tracer    trace.Tracer
	Completed metric.Int64Counter
	Duration  metric.Float64Histogram
	shutdown  func(context.Context) error
}

func New(ctx context.Context, logger *slog.Logger) (*Telemetry, error) {
	otel.SetErrorHandler(errorHandler{logger})
	res := resource.NewSchemaless(attribute.String("service.name", "lgtm-backend"))
	var traceOptions []otlptracehttp.Option
	if os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT") == "" && os.Getenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT") == "" {
		traceOptions = append(traceOptions, otlptracehttp.WithEndpointURL("http://localhost:4318/v1/traces"))
	}
	var metricOptions []otlpmetrichttp.Option
	if os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT") == "" && os.Getenv("OTEL_EXPORTER_OTLP_METRICS_ENDPOINT") == "" {
		metricOptions = append(metricOptions, otlpmetrichttp.WithEndpointURL("http://localhost:4318/v1/metrics"))
	}
	te, err := otlptracehttp.New(ctx, traceOptions...)
	if err != nil {
		return nil, err
	}
	me, err := otlpmetrichttp.New(ctx, metricOptions...)
	if err != nil {
		return nil, err
	}
	tp := sdktrace.NewTracerProvider(sdktrace.WithBatcher(te), sdktrace.WithResource(res))
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(sdkmetric.NewPeriodicReader(me, sdkmetric.WithInterval(5*time.Second))), sdkmetric.WithResource(res))
	otel.SetTracerProvider(tp)
	otel.SetMeterProvider(mp)
	meter := mp.Meter("lgtm/backend")
	completed, err := meter.Int64Counter("lgtm.executions", metric.WithDescription("Completed execution requests"))
	if err != nil {
		return nil, err
	}
	duration, err := meter.Float64Histogram("lgtm.request.duration", metric.WithUnit("s"))
	if err != nil {
		return nil, err
	}
	return &Telemetry{Tracer: tp.Tracer("lgtm/backend"), Completed: completed, Duration: duration, shutdown: func(ctx context.Context) error { return errors.Join(mp.Shutdown(ctx), tp.Shutdown(ctx)) }}, nil
}

func (t *Telemetry) Shutdown(ctx context.Context) error { return t.shutdown(ctx) }

type errorHandler struct{ logger *slog.Logger }

func (h errorHandler) Handle(err error) { h.logger.Error("telemetry export failed", "error", err) }
