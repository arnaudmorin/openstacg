package volume

import (
	"net/url"
	"sort"
	"strings"

	"gopenstackclient/internal/app"
)

func init() {
	r := app.Register
	clusterShow := func(o M) any {
		return cols(o, "Name", "name", "Binary", "binary", "State", "state", "Status", "status", "Disabled Reason", "disabled_reason", "Hosts", "num_hosts",
			"Down Hosts", "num_down_hosts", "Last Heartbeat", "last_heartbeat", "Created At", "created_at", "Updated At", "updated_at",
			"Replication Status", "replication_status", "Frozen", "frozen", "Active Backend ID", "active_backend_id")
	}
	r("block storage cluster list", func(c *app.Ctx) (any, error) {
		a := c.Args
		if err := needLegacy(c, "3.7", "block storage cluster list"); err != nil {
			return nil, err
		}
		q := url.Values{}
		for _, x := range [][2]string{{"cluster", "name"}, {"binary", "binary"}, {"num_hosts", "num_hosts"}, {"num_down_hosts", "num_down_hosts"}} {
			if a.IsSet(x[0]) {
				q.Set(x[1], a.Str(x[0]))
			}
		}
		if a.IsSet("is_up") {
			q.Set("is_up", app.PyBool(a.Bool("is_up")))
		}
		if a.IsSet("is_disabled") {
			q.Set("disabled", app.PyBool(a.Bool("is_disabled")))
		}
		path := "/clusters"
		if a.Bool("long") {
			path += "/detail"
		}
		o, err := lreq(c, "GET", path, nil, q)
		if err != nil {
			return nil, err
		}
		cl := []app.Col{{Header: "Name"}, {Header: "Binary"}, {Header: "State"}, {Header: "Status"}}
		if a.Bool("long") {
			for _, h := range []string{"Num Hosts", "Num Down Hosts", "Last Heartbeat", "Disabled Reason", "Created At", "Updated At"} {
				cl = append(cl, app.Col{Header: h})
			}
		}
		return app.MakeList(app.ToMaps(o["clusters"]), cl), nil
	})
	r("block storage cluster set", func(c *app.Ctx) (any, error) {
		a := c.Args
		if err := needLegacy(c, "3.7", "block storage cluster set"); err != nil {
			return nil, err
		}
		if a.Truthy("disabled_reason") && !a.Bool("disabled") {
			return nil, app.Errorf("Cannot specify --disable-reason without --disable")
		}
		action := "enable"
		body := M{"name": a.Str("cluster"), "binary": a.Str("binary")}
		if a.Bool("disabled") {
			action = "disable"
			if a.IsSet("disabled_reason") {
				body["disabled_reason"] = a.Str("disabled_reason")
			}
		}
		o, err := lreq(c, "PUT", "/clusters/"+action, body, nil)
		if err != nil {
			return nil, err
		}
		return clusterShow(app.ToMapAny(o["cluster"])), nil
	})
	r("block storage cluster show", func(c *app.Ctx) (any, error) {
		if err := needLegacy(c, "3.7", "block storage cluster show"); err != nil {
			return nil, err
		}
		q := url.Values{}
		if c.Args.IsSet("binary") {
			q.Set("binary", c.Args.Str("binary"))
		}
		o, err := lreq(c, "GET", "/clusters/"+c.Args.Str("cluster"), nil, q)
		if err != nil {
			return nil, err
		}
		return clusterShow(app.ToMapAny(o["cluster"])), nil
	})
	logBody := func(c *app.Ctx) M {
		b := M{}
		for _, x := range [][2]string{{"service", "binary"}, {"host", "server"}, {"log_prefix", "prefix"}} {
			if c.Args.IsSet(x[0]) {
				b[x[1]] = c.Args.Str(x[0])
			}
		}
		return b
	}
	r("block storage log level list", func(c *app.Ctx) (any, error) {
		if !c.SupportsMV(svc, "3.32") {
			return nil, app.Errorf("--os-volume-api-version 3.32 or greater is required to support the 'block storage log level list' command")
		}
		o, err := c.Put(svc, "/os-services/get-log", logBody(c))
		if err != nil {
			return nil, err
		}
		l := app.MakeList(nil, []app.Col{{Header: "Binary"}, {Header: "Host"}, {Header: "Prefix"}, {Header: "Level"}})
		for _, e := range app.ToMaps(o["log_levels"]) {
			lv := app.ToMapAny(e["levels"])
			keys := app.SortedKeysOf(lv)
			sort.Strings(keys)
			for _, k := range keys {
				l.Rows = append(l.Rows, []any{e["binary"], e["host"], k, lv[k]})
			}
		}
		return l, nil
	})
	r("block storage log level set", func(c *app.Ctx) (any, error) {
		if !c.SupportsMV(svc, "3.32") {
			return nil, app.Errorf("--os-volume-api-version 3.32 or greater is required to support the 'block storage log level set' command")
		}
		b := logBody(c)
		b["level"] = c.Args.Str("level")
		_, err := c.Request(svc, "PUT", "/os-services/set-log", b, nil, nil)
		return nil, err
	})
	r("block storage resource filter list", func(c *app.Ctx) (any, error) {
		if !c.SupportsMV(svc, "3.33") {
			return nil, app.Errorf("--os-volume-api-version 3.33 or greater is required to support the 'block storage resource filter list' command")
		}
		data, err := c.List(svc, "/resource_filters", "resource_filters", nil)
		if err != nil {
			return nil, err
		}
		return app.MakeListNone(app.SDKList("volume.ResourceFilter", data), []app.Col{{Header: "Resource", Key: "resource"}, {Header: "Filters", Key: "filters", Fmt: app.FList}}), nil
	})
	r("block storage resource filter show", func(c *app.Ctx) (any, error) {
		if !c.SupportsMV(svc, "3.33") {
			return nil, app.Errorf("--os-volume-api-version 3.33 or greater is required to support the 'block storage resource filter show' command")
		}
		data, err := c.List(svc, "/resource_filters", "resource_filters", url.Values{"resource": {c.Args.Str("resource")}})
		if err != nil {
			return nil, err
		}
		if len(data) == 0 {
			return nil, app.Errorf("StopIteration")
		}
		d := app.SDK("volume.ResourceFilter", data[0])
		return app.ShowPairs("Resource", d["resource"], "Filters", app.FList(d["filters"])), nil
	})
	manageable := func(kind, what string) app.Handler {
		return func(c *app.Ctx) (any, error) {
			a := c.Args
			if !a.IsSet("host") && !a.IsSet("cluster") {
				return nil, app.Errorf("Either <host> or '--cluster <cluster>' needs to be provided to run the '%s' command", what)
			}
			if err := needLegacy(c, "3.8", what); err != nil {
				return nil, err
			}
			if a.Truthy("cluster") && !legacyGE(c, "3.17") {
				return nil, app.Errorf("--os-volume-api-version 3.17 or greater is required to support the '--cluster' option")
			}
			detailed := a.Bool("long")
			if a.IsSet("detailed") {
				switch strings.ToLower(strings.TrimSpace(a.Str("detailed"))) {
				case "1", "t", "true", "on", "y", "yes":
					detailed = true
					c.Warn("The --detailed option has been deprecated. Use --long instead.")
				default:
					detailed = false
					c.Warn("The --detailed option has been deprecated. Unset it.")
				}
			}
			q := url.Values{}
			for _, k := range []string{"host", "marker", "limit", "offset", "sort", "cluster"} {
				if a.IsSet(k) {
					q.Set(k, a.Str(k))
				}
			}
			path := "/manageable_" + kind
			if detailed {
				path += "/detail"
			}
			o, err := lreq(c, "GET", path, nil, q)
			if err != nil {
				return nil, err
			}
			cl := []app.Col{{Header: "reference", Key: "reference"}, {Header: "size", Key: "size"}, {Header: "safe_to_manage", Key: "safe_to_manage"}}
			if kind == "snapshots" {
				cl = append(cl, app.Col{Header: "source_reference", Key: "source_reference"})
			}
			if detailed {
				cl = append(cl, app.Col{Header: "reason_not_safe", Key: "reason_not_safe"}, app.Col{Header: "cinder_id", Key: "cinder_id"}, app.Col{Header: "extra_info", Key: "extra_info"})
			}
			return app.MakeList(app.ToMaps(o["manageable-"+kind]), cl), nil
		}
	}
	r("block storage volume manageable list", manageable("volumes", "block storage volume manageable list"))
	r("block storage snapshot manageable list", manageable("snapshots", "block storage volume snapshot manageable list"))
	r("block storage cleanup", func(c *app.Ctx) (any, error) {
		a := c.Args
		if err := needLegacy(c, "3.24", "block storage cleanup"); err != nil {
			return nil, err
		}
		body := M{}
		for _, x := range [][2]string{{"cluster", "cluster_name"}, {"host", "host"}, {"binary", "binary"}, {"resource_id", "resource_id"}, {"resource_type", "resource_type"}, {"service_id", "service_id"}} {
			if a.IsSet(x[0]) {
				body[x[1]] = a.Raw(x[0])
			}
		}
		if a.IsSet("is_up") {
			body["is_up"] = a.Bool("is_up")
		}
		if a.IsSet("disabled") {
			body["disabled"] = a.Bool("disabled")
		}
		o, err := lreq(c, "POST", "/workers/cleanup", body, nil)
		if err != nil {
			return nil, err
		}
		l := app.MakeList(nil, []app.Col{{Header: "ID"}, {Header: "Cluster Name"}, {Header: "Host"}, {Header: "Binary"}, {Header: "Status"}})
		for _, x := range []struct{ key, st string }{{"cleaning", "Cleaning"}, {"unavailable", "Unavailable"}} {
			for _, s := range app.ToMaps(o[x.key]) {
				l.Rows = append(l.Rows, []any{s["id"], s["cluster_name"], s["host"], s["binary"], x.st})
			}
		}
		return l, nil
	})
}
