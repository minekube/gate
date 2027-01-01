package vivianite

import (
	"slices"
	"testing"
)

func TestTelemetryEnv(t *testing.T) {
	const http = "OTEL_EXPORTER_OTLP_PROTOCOL=http/protobuf"
	for name, test := range map[string]struct{ env, added []string }{
		"Gate doesn't report":    {[]string{"OTEL_EXPORTER_OTLP_ENDPOINT=http://a:4318", http}, []string{"OTEL_SDK_DISABLED=true"}},
		"Gate reports with gRPC": {[]string{"OTEL_METRICS_ENABLED=true"}, []string{"OTEL_SDK_DISABLED=true"}},
		"only metrics, no name":  {[]string{"OTEL_METRICS_ENABLED=true", http}, []string{"OTEL_TRACES_EXPORTER=none", "OTEL_SERVICE_NAME=gate-vivianite", "OTEL_RESOURCE_ATTRIBUTES="}},
		"a name among the attributes": {
			[]string{"OTEL_METRICS_ENABLED=true", "OTEL_TRACES_ENABLED=true", http, "OTEL_RESOURCE_ATTRIBUTES=region=fra,service.name=eu"},
			[]string{"OTEL_SERVICE_NAME=eu-vivianite", "OTEL_RESOURCE_ATTRIBUTES=region=fra"},
		},
		"everything with a name": {
			[]string{"OTEL_METRICS_ENABLED=true", "OTEL_TRACES_ENABLED=true", http, "OTEL_SERVICE_NAME=eu", "OTEL_RESOURCE_ATTRIBUTES=service.instance.id=7,region=fra,service.name=x"},
			[]string{"OTEL_SERVICE_NAME=eu-vivianite", "OTEL_RESOURCE_ATTRIBUTES=region=fra"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			if got, want := telemetryEnv(test.env), slices.Concat(test.env, test.added); !slices.Equal(got, want) {
				t.Errorf("got %q, want %q", got, want)
			}
		})
	}
}
