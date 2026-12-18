package data

import (
	"fmt"
	"reflect"
	"strings"
	"time"

	"github.com/weaviate/weaviate-go-client/v6/internal"
)

// MustEncode is an Encode wrapper that panics instead of returning an error.
func MustEncode[T any](v *T) map[string]any {
	m, err := Encode(v)
	if err != nil {
		panic(err)
	}
	return m
}

// Encode converts a Go struct into map[string]any.
// Use "json" tags to customize how struct field names get converted to map keys.
func Encode[T any](v *T) (map[string]any, error) {
	return encodeProperties(v, make(map[any]bool))
}

func encodeProperties(v any, visiting map[any]bool) (map[string]any, error) {
	// A struct can contain a slice that refers back to the same element.
	if visiting[v] {
		return nil, fmt.Errorf("cyclic object property of type %T", v)
	}
	visiting[v] = true
	defer delete(visiting, v)

	input := v
	src := reflect.ValueOf(v)
	var interfaces map[reflect.Value]bool
	for src.Kind() == reflect.Pointer || src.Kind() == reflect.Interface {
		if src.Kind() == reflect.Interface && !src.IsNil() {
			if interfaces == nil {
				interfaces = make(map[reflect.Value]bool)
			}
			if interfaces[src] {
				return nil, fmt.Errorf("cyclic interface value of type %T", v)
			}
			interfaces[src] = true
			// mapstructure unwraps pointers, but it needs the concrete value
			// when a pointer leads to an interface.
			input = src.Interface()
		}
		src = src.Elem()
	}

	m := make(map[string]any)
	if err := internal.Encode(input, m); err != nil {
		return nil, fmt.Errorf("encode: %w", err)
	}
	if _, custom := input.(internal.MapEncoder); !custom {
		if err := normalizeFields(src, m, visiting); err != nil {
			return nil, fmt.Errorf("encode: %w", err)
		}
	}
	return m, nil
}

// mapstructure converts time.Time to an empty map and leaves scalar pointers
// and slices of structs intact. Use the original fields for those values,
// keeping the field selection and nested maps produced by mapstructure.
func normalizeFields(src reflect.Value, props map[string]any, visiting map[any]bool) error {
	if src.Kind() != reflect.Struct {
		return nil
	}
	for i := range src.NumField() {
		field := src.Type().Field(i)
		if !field.IsExported() {
			continue
		}
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		if name == "-" {
			continue
		}
		if name == "" {
			name = field.Name
		}
		encoded, ok := props[name]
		if !ok {
			continue
		}

		value := src.Field(i)
		for value.Kind() == reflect.Pointer {
			value = value.Elem()
		}
		switch {
		case !value.IsValid():
			props[name] = nil
		case value.Type() == reflect.TypeFor[time.Time]():
			props[name] = value.Interface()
		case value.Kind() == reflect.Struct:
			if nested, ok := encoded.(map[string]any); ok {
				if err := normalizeFields(value, nested, visiting); err != nil {
					return err
				}
			}
		case value.Kind() == reflect.Slice:
			// Primitive arrays, including []time.Time, have dedicated wire types.
			elem := value.Type().Elem()
			if elem.Kind() != reflect.Struct || elem == reflect.TypeFor[time.Time]() {
				props[name] = value.Interface()
				continue
			}
			items := make([]map[string]any, value.Len())
			for j := range items {
				item, err := encodeProperties(value.Index(j).Addr().Interface(), visiting)
				if err != nil {
					return fmt.Errorf("%s[%d]: %w", name, j, err)
				}
				items[j] = item
			}
			props[name] = items
		case field.Type.Kind() == reflect.Pointer:
			props[name] = value.Interface()
		}
	}
	return nil
}
