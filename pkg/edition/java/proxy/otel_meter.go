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
	// Dynamic via backends: every dynamic (API-registered) backend is a process of
	// the engine, so this is the translation process count. The limit gauge is the
	// configured cap (0 = unlimited). The names are from when ViaLite was the only
	// engine, and stay for the dashboards that have them.
	_, err = meter.Int64ObservableGauge(
		"gate.vialite_dynamic_backends",
		metric.WithInt64Callback(func(ctx context.Context, o metric.Int64Observer) error {
			o.Observe(int64(p.via.DynamicBackendCount()))
			return nil
		}),
		metric.WithDescription("Current dynamic via backends (one translation process each)"),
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
		metric.WithDescription("Configured cap on concurrent dynamic via backends (0 = unlimited)"),
		metric.WithUnit("1"),
	)
	if err != nil {
		return err
	}

	return nil
}
