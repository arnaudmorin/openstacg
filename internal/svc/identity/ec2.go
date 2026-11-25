package identity

import (
	"gopenstackclient/internal/app"
)

func ec2User(c *app.Ctx) (string, error) {
	a := c.Args
	did := ""
	if a.Truthy("user_domain") {
		d, err := findDomainOSC(c, a.Str("user_domain"))
		if err != nil {
			return "", err
		}
		did = app.Str(d["id"])
	}
	if a.Truthy("user") {
		u, err := oscFind(c, fUser, a.Str("user"), did)
		if err != nil {
			return "", err
		}
		return app.Str(u["id"]), nil
	}
	return c.S().UserID(), nil
}

func ec2Info(o M) any {
	info := map[string]any{}
	for k, v := range o {
		info[k] = v
	}
	if v, ok := info["tenant_id"]; ok {
		info["project_id"] = v
		delete(info, "tenant_id")
	}
	return app.ShowMap(info)
}

func init() {
	r := app.Register
	r("ec2 credentials create", func(c *app.Ctx) (any, error) {
		a := c.Args
		uid, err := ec2User(c)
		if err != nil {
			return nil, err
		}
		pdid := ""
		if a.Truthy("project_domain") {
			d, err := findDomainOSC(c, a.Str("project_domain"))
			if err != nil {
				return nil, err
			}
			pdid = app.Str(d["id"])
		}
		project := c.S().ProjectID()
		if a.Truthy("project") {
			p, err := oscFind(c, fProject, a.Str("project"), pdid)
			if err != nil {
				return nil, err
			}
			project = app.Str(p["id"])
		}
		o, err := c.PostKey(svc, "/users/"+uid+"/credentials/OS-EC2", "credential", M{"tenant_id": project})
		if err != nil {
			return nil, err
		}
		return ec2Info(o), nil
	})
	r("ec2 credentials delete", func(c *app.Ctx) (any, error) {
		uid, err := ec2User(c)
		if err != nil {
			return nil, err
		}
		items := c.Args.List("access_key")
		failed := 0
		for _, k := range items {
			if err := c.Delete(svc, "/users/"+uid+"/credentials/OS-EC2/"+k); err != nil {
				failed++
				c.Error("Failed to delete EC2 credentials with access key '%s': %s", k, err)
			}
		}
		if failed > 0 {
			return nil, app.Errorf("%d of %d EC2 keys failed to delete.", failed, len(items))
		}
		return nil, nil
	})
	r("ec2 credentials list", func(c *app.Ctx) (any, error) {
		uid, err := ec2User(c)
		if err != nil {
			return nil, err
		}
		data, err := c.List(svc, "/users/"+uid+"/credentials/OS-EC2", "credentials", nil)
		if err != nil {
			return nil, err
		}
		return app.MakeList(data, []app.Col{{Header: "Access", Key: "access"}, {Header: "Secret", Key: "secret"}, {Header: "Project ID", Key: "tenant_id"}, {Header: "User ID", Key: "user_id"}}), nil
	})
	r("ec2 credentials show", func(c *app.Ctx) (any, error) {
		uid, err := ec2User(c)
		if err != nil {
			return nil, err
		}
		o, err := c.GetKey(svc, "/users/"+uid+"/credentials/OS-EC2/"+c.Args.Str("access_key"), "credential", nil)
		if err != nil {
			return nil, err
		}
		return ec2Info(o), nil
	})
}
