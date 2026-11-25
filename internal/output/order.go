package output

import (
	"bytes"
	"encoding/json"
	"reflect"
	"sync"
)

// Key order registry: Python dicts keep insertion order (server JSON order),
// Go maps don't. We remember the order of decoded maps by identity.
var (
	orderMu sync.Mutex
	orders  = map[uintptr][]string{}
)

func mapID(m map[string]any) uintptr { return reflect.ValueOf(m).Pointer() }

// RegisterOrder records the key order of m.
func RegisterOrder(m map[string]any, keys []string) {
	if m == nil {
		return
	}
	orderMu.Lock()
	orders[mapID(m)] = keys
	orderMu.Unlock()
}

// KeysInOrder returns m's keys in recorded order when it is still valid,
// otherwise sorted.
func KeysInOrder(m map[string]any) []string {
	orderMu.Lock()
	keys, ok := orders[mapID(m)]
	orderMu.Unlock()
	if ok {
		seen := map[string]bool{}
		var out []string
		for _, k := range keys {
			if _, has := m[k]; has && !seen[k] {
				seen[k] = true
				out = append(out, k)
			}
		}
		if len(out) == len(m) {
			return out
		}
		for _, k := range SortedKeys(m) {
			if !seen[k] {
				out = append(out, k)
			}
		}
		return out
	}
	return SortedKeys(m)
}

// DecodeOrdered decodes JSON (numbers as json.Number) recording key order.
func DecodeOrdered(data []byte) (any, error) {
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	return decodeValue(d)
}

func decodeValue(d *json.Decoder) (any, error) {
	t, err := d.Token()
	if err != nil {
		return nil, err
	}
	switch v := t.(type) {
	case json.Delim:
		switch v {
		case '{':
			m := map[string]any{}
			var keys []string
			for d.More() {
				kt, err := d.Token()
				if err != nil {
					return nil, err
				}
				k := kt.(string)
				val, err := decodeValue(d)
				if err != nil {
					return nil, err
				}
				if _, dup := m[k]; !dup {
					keys = append(keys, k)
				}
				m[k] = val
			}
			if _, err := d.Token(); err != nil {
				return nil, err
			}
			RegisterOrder(m, keys)
			return m, nil
		case '[':
			l := []any{}
			for d.More() {
				val, err := decodeValue(d)
				if err != nil {
					return nil, err
				}
				l = append(l, val)
			}
			if _, err := d.Token(); err != nil {
				return nil, err
			}
			return l, nil
		}
	}
	return t, nil
}
