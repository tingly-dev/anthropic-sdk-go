package requestconfig

import (
	"strings"

	"go.opentelemetry.io/otel/attribute"
)

// Tingly extension: lives in a sidecar file so the generated span code stays
// byte-identical to upstream.

// cloneStringValues replaces each string and string slice value of attrs, in
// place, with a copy. The span's start attributes come from the application's
// parameters (model, effort, service tier, resource IDs, the agent ID), and an
// application that reads those out of a received body (gjson) has strings that
// are substrings of it. A batch span processor keeps each span until it exports
// it, so without a copy every queued span would keep that whole body alive.
func cloneStringValues(attrs []attribute.KeyValue) []attribute.KeyValue {
	for i, kv := range attrs {
		switch kv.Value.Type() {
		case attribute.STRING:
			attrs[i] = kv.Key.String(strings.Clone(kv.Value.AsString()))
		case attribute.STRINGSLICE:
			values := kv.Value.AsStringSlice()
			for j, v := range values {
				values[j] = strings.Clone(v)
			}
			attrs[i] = kv.Key.StringSlice(values)
		}
	}
	return attrs
}
