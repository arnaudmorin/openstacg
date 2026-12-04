package dns

import (
	"net/url"
	"sort"
	"strings"

	"github.com/arnaudmorin/openstacg/internal/cli"
)

var quotaKeys = []string{"api_export_size", "recordset_records", "zone_records", "zone_recordsets", "zones"}

var descNullable = []field{{flag: "description", key: "description"}}

func init() {
	quotaFlags := []cli.Flag{cli.Str("project", "Project (name or ID, default: current project)")}
	for _, k := range quotaKeys {
		quotaFlags = append(quotaFlags, cli.Int(strings.ReplaceAll(k, "_", "-"), "New value of the "+k+" quota"))
	}
	register(
		cli.Cmd{Name: "tld create", Help: "Create a TLD (admin)", Out: cli.OutShow,
			Flags: []cli.Flag{cli.Str("name", "Name of the TLD").Req(), cli.Str("description", "Description of the TLD")},
			Run:   createCmd(resTLD, []field{{flag: "name", key: "name"}, {flag: "description", key: "description"}}, nil)},
		cli.Cmd{Name: "tld list", Help: "List TLDs", Out: cli.OutList,
			Flags: join([]cli.Flag{cli.Str("name", "Filter by name"), cli.Str("description", "Filter by description")}, pageFlags),
			Run: func(c *cli.Ctx) error {
				return list(c, resTLD.Path, "tlds", query{"name": "name", "description": "description"}.values(c), cols("id", "name", "description"), nil)
			}},
		cli.Cmd{Name: "tld show", Help: "Show TLD details", Out: cli.OutShow, Args: arg("tld", "The TLD (name or ID)"), Run: showCmd(resTLD, "tld")},
		cli.Cmd{Name: "tld set", Help: "Set TLD properties (admin)", Out: cli.OutShow, Args: arg("tld", "The TLD (name or ID)"),
			Flags: append([]cli.Flag{cli.Str("name", "New name of the TLD"), cli.Str("description", "Description of the TLD")}, noFlags(descNullable)...),
			Excl:  noExcl(descNullable),
			Run:   setCmd(resTLD, "tld", []field{{flag: "name", key: "name"}, {flag: "description", key: "description"}}, descNullable)},
		cli.Cmd{Name: "tld delete", Help: "Delete TLDs (admin)", Args: many("tld", "TLDs to delete (name or ID)"), Run: deleteCmd(resTLD, "tld")},

		cli.Cmd{Name: "tsigkey create", Help: "Create a TSIG key (admin)", Out: cli.OutShow,
			Flags: []cli.Flag{
				cli.Str("name", "Name of the key").Req(), cli.Str("algorithm", "Algorithm of the key").Req(),
				cli.Str("secret", "Secret of the key").Req(), cli.Str("scope", "Scope of the key").OneOf("POOL", "ZONE").Upper().Req(),
				cli.Str("resource-id", "ID of the pool or zone the key is for").Req(),
			},
			Run: createCmd(resTsigkey, tsigFields, nil)},
		cli.Cmd{Name: "tsigkey list", Help: "List TSIG keys (admin)", Out: cli.OutList,
			Flags: join([]cli.Flag{cli.Str("name", "Filter by name"), cli.Str("algorithm", "Filter by algorithm"),
				cli.Str("scope", "Filter by scope").OneOf("POOL", "ZONE").Upper()}, pageFlags),
			Run: func(c *cli.Ctx) error {
				return list(c, resTsigkey.Path, "tsigkeys", query{"name": "name", "algorithm": "algorithm", "scope": "scope"}.values(c),
					cols("id", "name", "algorithm", "scope", "resource_id"), nil)
			}},
		cli.Cmd{Name: "tsigkey show", Help: "Show TSIG key details (admin)", Out: cli.OutShow, Args: arg("tsigkey", "The key (name or ID)"),
			Run: showCmd(resTsigkey, "tsigkey")},
		cli.Cmd{Name: "tsigkey set", Help: "Set TSIG key properties (admin)", Out: cli.OutShow, Args: arg("tsigkey", "The key (name or ID)"),
			Flags: []cli.Flag{cli.Str("name", "New name of the key"), cli.Str("algorithm", "Algorithm of the key"),
				cli.Str("secret", "Secret of the key"), cli.Str("scope", "Scope of the key").OneOf("POOL", "ZONE").Upper(),
				cli.Str("resource-id", "ID of the pool or zone the key is for")},
			Run: setCmd(resTsigkey, "tsigkey", tsigFields, nil)},
		cli.Cmd{Name: "tsigkey delete", Help: "Delete TSIG keys (admin)", Args: many("tsigkey", "Keys to delete (name or ID)"), Run: deleteCmd(resTsigkey, "tsigkey")},

		cli.Cmd{Name: "zone blacklist create", Help: "Create a zone blacklist (admin)", Out: cli.OutShow,
			Flags: []cli.Flag{cli.Str("pattern", "Regular expression of the blacklisted zone names").Req(), cli.Str("description", "Description of the blacklist")},
			Run:   createCmd(resBlack, blackFields, nil)},
		cli.Cmd{Name: "zone blacklist list", Help: "List zone blacklists (admin)", Out: cli.OutList,
			Flags: join([]cli.Flag{cli.Str("pattern", "Filter by pattern")}, pageFlags),
			Run: func(c *cli.Ctx) error {
				return list(c, resBlack.Path, "blacklists", query{"pattern": "pattern"}.values(c), cols("id", "pattern", "description"), nil)
			}},
		cli.Cmd{Name: "zone blacklist show", Help: "Show zone blacklist details (admin)", Out: cli.OutShow,
			Args: arg("blacklist", "ID of the blacklist"), Run: showByID(resBlack, "blacklist")},
		cli.Cmd{Name: "zone blacklist set", Help: "Set zone blacklist properties (admin)", Out: cli.OutShow,
			Args: arg("blacklist", "ID of the blacklist"),
			Flags: append([]cli.Flag{cli.Str("pattern", "Regular expression of the blacklisted zone names"),
				cli.Str("description", "Description of the blacklist")}, noFlags(descNullable)...),
			Excl: noExcl(descNullable),
			Run:  setCmd(resBlack, "blacklist", blackFields, descNullable)},
		cli.Cmd{Name: "zone blacklist delete", Help: "Delete zone blacklists (admin)", Args: many("blacklist", "IDs of the blacklists"),
			Run: deleteCmd(resBlack, "blacklist")},

		cli.Cmd{Name: "dns quota list", Help: "Show the DNS quotas of a project", Out: cli.OutShow,
			Flags: []cli.Flag{cli.Str("project", "Project (name or ID, default: current project)")},
			Run: func(c *cli.Ctx) error {
				p, err := dnsQuotaPath(c)
				if err != nil {
					return err
				}
				m, err := c.Get(svc, p, nil)
				if err != nil {
					return err
				}
				return c.PrintObj(m)
			}},
		cli.Cmd{Name: "dns quota set", Help: "Set the DNS quotas of a project (admin)", Out: cli.OutShow, Flags: quotaFlags,
			Run: func(c *cli.Ctx) error {
				body := M{}
				for _, k := range quotaKeys {
					if f := strings.ReplaceAll(k, "_", "-"); c.Has(f) {
						body[k] = c.Int(f)
					}
				}
				if len(body) == 0 {
					return cli.Errorf("give at least one quota to set")
				}
				p, err := dnsQuotaPath(c)
				if err != nil {
					return err
				}
				m, err := c.Patch(svc, p, body)
				if err != nil {
					return err
				}
				return c.PrintObj(m)
			}},
		cli.Cmd{Name: "dns quota reset", Help: "Reset the DNS quotas of a project to the defaults (admin)",
			Flags: []cli.Flag{cli.Str("project", "Project (name or ID, default: current project)")},
			Run: func(c *cli.Ctx) error {
				p, err := dnsQuotaPath(c)
				if err != nil {
					return err
				}
				return c.Delete(svc, p)
			}},
		cli.Cmd{Name: "dns limit list", Help: "Show the DNS limits", Out: cli.OutList,
			Run: func(c *cli.Ctx) error {
				m, err := c.Get(svc, "/limits", nil)
				if err != nil {
					return err
				}
				keys := make([]string, 0, len(m))
				for k := range m {
					keys = append(keys, k)
				}
				sort.Strings(keys)
				rows := make([]M, len(keys))
				for i, k := range keys {
					rows[i] = M{"name": k, "value": m[k]}
				}
				return c.PrintList(rows, cols("name", "value"))
			}},
		cli.Cmd{Name: "dns service list", Help: "List the designate services (admin)", Out: cli.OutList,
			Flags: []cli.Flag{cli.Str("hostname", "Filter by hostname"), cli.Str("service-name", "Filter by service name"),
				cli.Str("status", "Filter by status").OneOf("UP", "DOWN", "WARNING").Upper()},
			Run: func(c *cli.Ctx) error {
				q := query{"hostname": "hostname", "service-name": "service_name", "status": "status"}.values(c)
				return list(c, resStatus.Path, "service_statuses", q, cols("id", "hostname", "service_name", "status", "stats", "capabilities", "heartbeated_at"), nil)
			}},
		cli.Cmd{Name: "dns service show", Help: "Show a designate service (admin)", Out: cli.OutShow,
			Args: arg("service", "ID of the service"), Run: showByID(resStatus, "service")},
		cli.Cmd{Name: "dns pool list", Help: "List the DNS server pools (admin)", Out: cli.OutList,
			Run: func(c *cli.Ctx) error {
				return list(c, resPool.Path, "pools", url.Values{}, cols("id", "name", "description", "ns_records", "attributes", "project_id"), nil)
			}},
		cli.Cmd{Name: "dns pool show", Help: "Show a DNS server pool (admin)", Out: cli.OutShow, Args: arg("pool", "The pool (name or ID)"),
			Run: showCmd(resNoFilter(resPool), "pool")},
	)
}

var tsigFields = []field{{flag: "name", key: "name"}, {flag: "algorithm", key: "algorithm"}, {flag: "secret", key: "secret"},
	{flag: "scope", key: "scope"}, {flag: "resource-id", key: "resource_id"}}

var blackFields = []field{{flag: "pattern", key: "pattern"}, {flag: "description", key: "description"}}

func dnsQuotaPath(c *cli.Ctx) (string, error) {
	ref := c.Str("project")
	if ref == "" {
		id, err := c.CurrentProjectID()
		return "/quotas/" + esc(id), err
	}
	id, err := c.ProjectID(ref, "")
	return "/quotas/" + esc(id), err
}
