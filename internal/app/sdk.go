package app

import (
	"encoding/json"
	"sort"
	"strings"

	"gopenstackclient/internal/cloud"
	"gopenstackclient/internal/output"
	"gopenstackclient/internal/spec"
)

func deepCopy(v any) any {
	switch t := v.(type) {
	case map[string]any:
		m := map[string]any{}
		for k, x := range t {
			m[k] = deepCopy(x)
		}
		return m
	case []any:
		l := make([]any, len(t))
		for i, x := range t {
			l[i] = deepCopy(x)
		}
		return l
	case float64:
		if t == float64(int64(t)) {
			return json.Number(output.PyStr(int64(t)))
		}
		return json.Number(output.PyStr(t))
	}
	return v
}

// SDK converts an API object to an openstacksdk resource dict (to_dict with
// body+computed, ignore_none=False): keys are SDK attribute names, missing
// attributes take their default (usually None).
func SDK(res string, o M) M {
	r := spec.SDK(res)
	out := M{}
	known := map[string]bool{}
	for _, a := range r.Attrs {
		attr, _ := a[0].(string)
		name, _ := a[1].(string)
		known[name] = true
		if v, ok := o[name]; ok {
			out[attr] = v
		} else if _, done := out[attr]; !done {
			out[attr] = deepCopy(a[3])
		}
	}
	// type conversions (bool / BoolStr)
	for _, a := range r.Attrs {
		if len(a) > 7 && (a[7] == "bool" || a[7] == "BoolStr") {
			attr, _ := a[0].(string)
			if s, ok := out[attr].(string); ok {
				out[attr] = strings.EqualFold(s, "true")
			}
		}
	}
	// aliases (resolved when the attribute itself is unset)
	for _, a := range r.Attrs {
		if len(a) > 5 && a[5] != nil {
			attr, _ := a[0].(string)
			alias, _ := a[5].(string)
			if out[attr] == nil && out[alias] != nil {
				out[attr] = out[alias]
			}
		}
	}
	if out["id"] == nil {
		for _, a := range r.Attrs {
			if len(a) > 4 && a[4] == true {
				if v := out[a[0].(string)]; v != nil {
					out["id"] = v
				}
			}
		}
	}
	// to_dict order: attributes present in the body (server order) first,
	// then the remaining attributes in class order.
	var order []string
	seenA := map[string]bool{}
	byName := map[string]string{}
	for _, a := range r.Attrs {
		attr, _ := a[0].(string)
		name, _ := a[1].(string)
		if _, ok := byName[name]; !ok {
			byName[name] = attr
		}
	}
	for _, k := range output.KeysInOrder(o) {
		if attr, ok := byName[k]; ok && !seenA[attr] {
			seenA[attr] = true
			order = append(order, attr)
		}
	}
	for _, a := range r.Attrs {
		attr, _ := a[0].(string)
		if !seenA[attr] {
			seenA[attr] = true
			order = append(order, attr)
		}
	}
	if r.Unknown {
		for k, v := range o {
			if !known[k] {
				out[k] = v
			}
		}
		order = append(order, output.KeysInOrder(o)...)
	}
	output.RegisterOrder(out, order)
	return out
}

// SDKList converts a list of API objects.
func SDKList(res string, l []M) []M {
	out := make([]M, len(l))
	for i, o := range l {
		out[i] = SDK(res, o)
	}
	return out
}

// SDKShow mimics utils.get_osc_show_columns_for_sdk_resource + get_dict_properties.
func SDKShow(d M, columnMap map[string]string, hidden []string, formatters map[string]func(any) any) *output.ShowOne {
	display := map[string]bool{}
	for k := range d {
		display[k] = true
	}
	for _, h := range hidden {
		delete(display, h)
	}
	attrMap := map[string]string{}
	for sdkAttr, osc := range columnMap {
		if display[sdkAttr] {
			attrMap[osc] = sdkAttr
			delete(display, sdkAttr)
		}
		display[osc] = true
	}
	names := make([]string, 0, len(display))
	for k := range display {
		names = append(names, k)
	}
	sort.Strings(names)
	s := &output.ShowOne{}
	for _, n := range names {
		attr := n
		if a, ok := attrMap[n]; ok {
			attr = a
		}
		v, ok := d[attr]
		if !ok {
			v = ""
		}
		if f, ok := formatters[attr]; ok {
			v = f(v)
		} else if f, ok := formatters[n]; ok {
			v = f(v)
		}
		s.Columns = append(s.Columns, n)
		s.Values = append(s.Values, v)
	}
	return s
}

// SDKFetch GETs a resource like Resource.fetch, formatting 404 errors as
// openstacksdk's ResourceNotFound ("No <Resource> found for <id>: ...").
func (c *Ctx) SDKFetch(svc, path, key, resource string, id any) (M, error) {
	o, err := c.GetKey(svc, path, key, nil)
	if err != nil {
		if he, ok := err.(*cloud.HTTPError); ok && he.Status == 404 {
			msg := strings.TrimPrefix(he.Error(), "NotFoundException: 404: ")
			return nil, Errorf("No %s found for %s: %s", resource, output.PyStr(id), msg)
		}
	}
	return o, err
}

// SDKOriginal mimics Resource.to_dict(original_names=True): keys are server
// names, missing attributes take their default (None), in attribute order.
func SDKOriginal(res string, o M) M {
	r := spec.SDK(res)
	out := M{}
	var order []string
	seen := map[string]bool{}
	for _, a := range r.Attrs {
		name, _ := a[1].(string)
		if seen[name] {
			continue
		}
		seen[name] = true
		order = append(order, name)
		if v, ok := o[name]; ok {
			out[name] = v
		} else {
			out[name] = deepCopy(a[3])
		}
	}
	for _, a := range r.Attrs {
		if len(a) > 7 && (a[7] == "bool" || a[7] == "BoolStr") {
			name, _ := a[1].(string)
			if s, ok := out[name].(string); ok {
				out[name] = strings.EqualFold(s, "true")
			}
		}
	}
	if r.Unknown {
		for _, k := range output.KeysInOrder(o) {
			if !seen[k] {
				out[k] = o[k]
				order = append(order, k)
			}
		}
	}
	// present attributes first (server order)
	var ord2 []string
	in := map[string]bool{}
	for _, k := range output.KeysInOrder(o) {
		if seen[k] && !in[k] {
			in[k] = true
			ord2 = append(ord2, k)
		}
	}
	for _, k := range order {
		if !in[k] {
			in[k] = true
			ord2 = append(ord2, k)
		}
	}
	output.RegisterOrder(out, ord2)
	return out
}

// SDKAka adds the "aka" names of attributes (Resource.keys()).
func SDKAka(res string, d M) M {
	for _, a := range spec.SDK(res).Attrs {
		if len(a) > 6 && a[6] != nil {
			attr, _ := a[0].(string)
			aka, _ := a[6].(string)
			d[aka] = d[attr]
		}
	}
	return d
}

// SDKClassOrder is SDK() with keys in class attribute order (to_dict
// without a server body ordering, e.g. computed=False dumps).
func SDKClassOrder(res string, o M) M {
	d := SDK(res, o)
	var order []string
	seen := map[string]bool{}
	for _, a := range spec.SDK(res).Attrs {
		attr, _ := a[0].(string)
		if _, ok := d[attr]; ok && !seen[attr] {
			seen[attr] = true
			order = append(order, attr)
		}
	}
	for _, k := range output.KeysInOrder(d) {
		if !seen[k] {
			order = append(order, k)
		}
	}
	output.RegisterOrder(d, order)
	return d
}
