package proxy

import (
	"context"

	connectiontelemetry "go.minekube.com/gate/pkg/telemetry/connection"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/metric"
)

var (
	meter  = otel.Meter("java/proxy")
	tracer = otel.Tracer("java/proxy")
)

func (p *Proxy) initMeter() error {
	observations, err := connectiontelemetry.DefaultObserver(meter)
	if err != nil {
		return err
	}
	p.connectionObservations = observations
	// player count metric
	_, err = meter.Int64ObservableGauge(
		"gate.player_count",
		metric.WithInt64Callback(func(ctx context.Context, o metric.Int64Observer) error {
			o.Observe(int64(p.PlayerCount()))
			return nil
		}),
		metric.WithDescription("The current total player count on the proxy"),
		metric.WithUnit("1"),
	)
	if err != nil {
		return err
	}
	// registered servers metric
	_, err = meter.Int64ObservableGauge(
		"gate.registered_servers",
		metric.WithInt64Callback(func(ctx context.Context, o metric.Int64Observer) error {
			o.Observe(int64(len(p.Servers())))
			return nil
		}),
		metric.WithDescription("The current total registered servers on the proxy"),
		metric.WithUnit("1"),
	)
	if err != nil {
		return err
	}
	// ViaLite dynamic backends: in subprocess mode every dynamic (API-registered)
	// backend is its own native runtime process, so this is the translation
	// process count. The limit gauge is the configured cap (0 = unlimited).
	_, err = meter.Int64ObservableGauge(
		"gate.vialite_dynamic_backends",
		metric.WithInt64Callback(func(ctx context.Context, o metric.Int64Observer) error {
			o.Observe(int64(p.via.DynamicBackendCount()))
			return nil
		}),
		metric.WithDescription("Current dynamic ViaLite backends (one native translation process each in subprocess mode)"),
		metric.WithUnit("1"),
	)
	if err != nil {
		return err
	}
	_, err = meter.Int64ObservableGauge(
		"gate.vialite_dynamic_backend_limit",
		metric.WithInt64Callback(func(ctx context.Context, o metric.Int64Observer) error {
			o.Observe(int64(p.via.DynamicBackendLimit()))
			return nil
		}),
		metric.WithDescription("Configured cap on concurrent dynamic ViaLite backends (0 = unlimited)"),
		metric.WithUnit("1"),
	)
	if err != nil {
		return err
	}

	return nil
}
