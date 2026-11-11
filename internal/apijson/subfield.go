package apijson

import (
	"encoding/json"

	"github.com/anthropics/anthropic-sdk-go/v2/packages/respjson"
	"reflect"
	"slices"
	"sync"
)

var subFieldIdxCache sync.Map // map[reflect.Type]map[string][]int

func subFieldIndexes(t reflect.Type) map[string][]int {
	if cached, ok := subFieldIdxCache.Load(t); ok {
		return cached.(map[string][]int)
	}
	indexes := map[string][]int{}
	if meta, ok := t.FieldByName("JSON"); ok {
		for _, field := range reflect.VisibleFields(meta.Type) {
			indexes[field.Name] = slices.Concat(meta.Index, field.Index)
		}
	}
	subFieldIdxCache.Store(t, indexes)
	return indexes
}

func getSubField(root reflect.Value, index []int, name string) reflect.Value {
	strct := root.FieldByIndex(index[:len(index)-1])
	if !strct.IsValid() {
		panic("couldn't find encapsulating struct for field " + name)
	}
	idx, ok := subFieldIndexes(strct.Type())[name]
	if !ok {
		return reflect.Value{}
	}
	return strct.FieldByIndex(idx)
}

func setMetadataSubField(root reflect.Value, index []int, name string, meta Field) {
	target := getSubField(root, index, name)
	if !target.IsValid() {
		return
	}

	if target.Type() == reflect.TypeOf(meta) {
		target.Set(reflect.ValueOf(meta))
	} else if respMeta := meta.toRespField(); target.Type() == reflect.TypeOf(respMeta) {
		target.Set(reflect.ValueOf(respMeta))
	}
}

func setMetadataExtraFields(root reflect.Value, index []int, name string, metaExtras map[string]Field) {
	// Param structs (embedders of packages/param.APIObject) have no "JSON"
	// metadata struct; getSubField finds nothing for them. Instead, preserve
	// unknown keys in the param metadata extras so they survive a
	// decode -> re-encode round trip, matching the v1 SDK behavior.
	setParamMetadataExtraFields(root, metaExtras)

	target := getSubField(root, index, name)
	if !target.IsValid() {
		return
	}

	if target.Type() == reflect.TypeOf(metaExtras) {
		target.Set(reflect.ValueOf(metaExtras))
		return
	}

	newMap := make(map[string]respjson.Field, len(metaExtras))
	if target.Type() == reflect.TypeOf(newMap) {
		for k, v := range metaExtras {
			newMap[k] = v.toRespField()
		}
		target.Set(reflect.ValueOf(newMap))
	}
}

// paramExtraFieldsSetter matches param structs that promote SetExtraFields.
var paramExtraFieldsSetter = reflect.TypeOf((*interface{ SetExtraFields(map[string]any) })(nil)).Elem()

// keepsParamExtraFields reports whether t is a param struct (an APIObject
// embedder) whose unknown keys should be preserved as extra fields. Upstream
// 2.18.0 only collects untyped extras for structs with a JSON metadata field;
// params have none, so the decoder must be told to collect them anyway.
func keepsParamExtraFields(t reflect.Type) bool {
	return reflect.PointerTo(t).Implements(paramExtraFieldsSetter)
}

// setParamMetadataExtraFields stores unknown keys into a param struct's
// embedded metadata (via the promoted SetExtraFields method) so they are
// re-emitted by param.MarshalObject. Structs without param metadata are
// unaffected.
func setParamMetadataExtraFields(root reflect.Value, metaExtras map[string]Field) {
	if len(metaExtras) == 0 || !root.CanAddr() || !root.CanInterface() {
		return
	}
	setter, ok := root.Addr().Interface().(interface{ SetExtraFields(map[string]any) })
	if !ok {
		return
	}
	extras := make(map[string]any, len(metaExtras))
	for k, f := range metaExtras {
		var v any
		if err := json.Unmarshal(json.RawMessage(f.raw), &v); err != nil {
			// Keep the raw payload if it is not valid JSON (e.g. an
			// invalid field) so nothing is silently dropped.
			v = json.RawMessage(f.raw)
		}
		extras[k] = v
	}
	setter.SetExtraFields(extras)
}

func (f Field) toRespField() respjson.Field {
	if f.IsMissing() {
		return respjson.Field{}
	} else if f.IsNull() {
		return respjson.NewField("null")
	} else if f.IsInvalid() {
		return respjson.NewInvalidField(f.raw)
	} else {
		return respjson.NewField(f.raw)
	}
}
