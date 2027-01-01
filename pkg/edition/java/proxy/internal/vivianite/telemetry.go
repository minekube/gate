package vivianite

import "strings"

// telemetryEnv returns env, the environment of Gate, with what Vivianite needs to
// report to the same OpenTelemetry collector under a name of its own. It only reports
// if Gate does, and in the one protocol that it speaks.
func telemetryEnv(env []string) []string {
	get := func(name string) string {
		value := ""
		for _, entry := range env {
			if it, ok := strings.CutPrefix(entry, name+"="); ok {
				value = it
			}
		}
		return value
	}
	env = env[:len(env):len(env)]
	metrics, traces := get("OTEL_METRICS_ENABLED") == "true", get("OTEL_TRACES_ENABLED") == "true"
	if !metrics && !traces || get("OTEL_EXPORTER_OTLP_PROTOCOL") != "http/protobuf" {
		return append(env, "OTEL_SDK_DISABLED=true")
	}
	if !metrics {
		env = append(env, "OTEL_METRICS_EXPORTER=none")
	}
	if !traces {
		env = append(env, "OTEL_TRACES_EXPORTER=none")
	}
	name := "gate"
	var attributes []string
	for _, attribute := range strings.Split(get("OTEL_RESOURCE_ATTRIBUTES"), ",") {
		key, value, _ := strings.Cut(attribute, "=")
		switch strings.TrimSpace(key) {
		case "service.name":
			name = strings.TrimSpace(value)
		case "", "service.instance.id", "service.version":
		default:
			attributes = append(attributes, attribute)
		}
	}
	if it := get("OTEL_SERVICE_NAME"); it != "" {
		name = it
	}
	return append(env, "OTEL_SERVICE_NAME="+name+"-vivianite", "OTEL_RESOURCE_ATTRIBUTES="+strings.Join(attributes, ","))
}
