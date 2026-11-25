package network

import (
	"net/url"

	"gopenstackclient/internal/app"
)

func init() {
	r := app.Register
	hidden := []string{"location", "tenant_id"}
	attrsOf := func(c *app.Ctx) (string, M, error) {
		rt, err := resRouter.Find(c, c.Args.Str("router"))
		if err != nil {
			return "", nil, err
		}
		attrs := M{"router_id": rt["id"]}
		setIfTruthy(c, attrs, "helper", "helper")
		setIfTruthy(c, attrs, "protocol", "protocol")
		setIfTruthy(c, attrs, "port", "port")
		return "/routers/" + app.Str(rt["id"]) + "/conntrack_helpers", attrs, nil
	}
	show := func(o M) any { return app.SDKShow(app.SDK("network.ConntrackHelper", o), nil, hidden, nil) }
	r("network l3 conntrack helper create", func(c *app.Ctx) (any, error) {
		path, attrs, err := attrsOf(c)
		if err != nil {
			return nil, err
		}
		delete(attrs, "router_id")
		o, err := c.PostKey(svc, path, "conntrack_helper", M{"conntrack_helper": attrs})
		if err != nil {
			return nil, err
		}
		return show(o), nil
	})
	r("network l3 conntrack helper delete", func(c *app.Ctx) (any, error) {
		path, _, err := attrsOf(c)
		if err != nil {
			return nil, err
		}
		items := c.Args.List("conntrack_helper_id")
		failed := 0
		for _, id := range items {
			if err := c.Delete(svc, path+"/"+id); err != nil {
				failed++
				c.Error("Failed to delete L3 conntrack helper with ID '%s': %s", id, err)
			}
		}
		if failed > 0 {
			return nil, app.Errorf("%d of %d L3 conntrack helpers failed to delete.", failed, len(items))
		}
		return nil, nil
	})
	r("network l3 conntrack helper list", func(c *app.Ctx) (any, error) {
		path, attrs, err := attrsOf(c)
		if err != nil {
			return nil, err
		}
		q := url.Values{}
		for k, v := range attrs {
			if k != "router_id" {
				q.Set(k, app.Str(v))
			}
		}
		data, err := c.List(svc, path, "conntrack_helpers", q)
		if err != nil {
			return nil, err
		}
		return List(app.SDKList("network.ConntrackHelper", data), []app.Col{{Header: "ID", Key: "id"}, {Header: "Router ID", Key: "router_id"},
			{Header: "Helper", Key: "helper"}, {Header: "Protocol", Key: "protocol"}, {Header: "Port", Key: "port"}}), nil
	})
	r("network l3 conntrack helper set", func(c *app.Ctx) (any, error) {
		path, attrs, err := attrsOf(c)
		if err != nil {
			return nil, err
		}
		delete(attrs, "router_id")
		_, err = c.Put(svc, path+"/"+c.Args.Str("conntrack_helper_id"), M{"conntrack_helper": attrs})
		return nil, err
	})
	r("network l3 conntrack helper show", func(c *app.Ctx) (any, error) {
		path, _, err := attrsOf(c)
		if err != nil {
			return nil, err
		}
		o, err := c.GetKey(svc, path+"/"+c.Args.Str("conntrack_helper_id"), "conntrack_helper", nil)
		if err != nil {
			return nil, err
		}
		return show(o), nil
	})
}
