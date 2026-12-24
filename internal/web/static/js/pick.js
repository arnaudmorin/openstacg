import { listAll, os } from './api.js';
import { define, load, peek } from './store.js';
import { R, me } from './resources.js';
import { pretty, short } from './dom.js';

const at = k => o => o[k];
const L = (svc, path, key, o = {}) => ({ svc, path, key, ...o });

const LISTS = {
  azs: { svc: 'compute', name: z => z, id: z => z, real: true },
  voltypes: L('volume', '/types', 'volume_types', { query: { is_public: 'None' } }),
  volazs: L('volume', '/os-availability-zone', 'availabilityZoneInfo', { name: at('zoneName'), id: at('zoneName'), real: true }),
  netazs: L('network', '/availability_zones', 'availability_zones', { id: at('name') }),
  lbazs: L('load-balancer', '/lbaas/availabilityzones', 'availability_zones', { id: at('name') }),
  shareazs: L('shared-file-system', '/availability-zones', 'availability_zones'),

  aggregates: L('compute', '/os-aggregates', 'aggregates'),
  aggsuuid: L('compute', '/os-aggregates', 'aggregates', { id: at('uuid') }),
  hypervisors: L('compute', '/os-hypervisors', 'hypervisors', { name: at('hypervisor_hostname'), real: true }),
  computesvcs: L('compute', '/os-services', 'services', { name: o => `${o.binary} · ${o.host}` }),
  migrations: L('compute', id => `/servers/${id}/migrations`, 'migrations', { parent: ['server', 'servers'], name: o => `${o.migration_type || 'migration'} · ${o.status}` }),
  srvactions: L('compute', id => `/servers/${id}/os-instance-actions`, 'instanceActions', { parent: ['server', 'servers'], id: at('request_id'), name: o => `${o.action} · ${o.start_time || ''}` }),

  qos: L('network', '/qos/policies', 'policies'),
  qosrules: L('network', id => `/qos/policies/${id}`, 'policy', { parent: ['qos_policy', 'qos'], pick: d => d?.rules || [], name: o => pretty(o.type) }),
  netflavors: L('network', '/flavors', 'flavors'),
  svcprofiles: L('network', '/service_profiles', 'service_profiles', { name: o => o.description || o.driver || short(o.id) }),
  addrgroups: L('network', '/address-groups', 'address_groups'),
  addrscopes: L('network', '/address-scopes', 'address_scopes'),
  subnetpools: L('network', '/subnetpools', 'subnetpools'),
  segments: L('network', '/segments', 'segments', { name: o => o.name || `${o.network_type} ${o.segmentation_id ?? ''}` }),
  segranges: L('network', '/network_segment_ranges', 'network_segment_ranges'),
  trunks: L('network', '/trunks', 'trunks'),
  agents: L('network', '/agents', 'agents', { name: o => `${o.agent_type} · ${o.host}` }),
  dragents: L('network', '/agents', 'agents', { query: { agent_type: 'BGP dynamic routing agent' }, name: o => o.host }),
  bgpspeakers: L('network', '/bgp-speakers', 'bgp_speakers'),
  bgppeers: L('network', '/bgp-peers', 'bgp_peers'),
  bgpvpns: L('network', '/bgpvpn/bgpvpns', 'bgpvpns'),
  bgpvpnnets: L('network', id => `/bgpvpn/bgpvpns/${id}/network_associations`, 'network_associations', { parent: ['bgpvpn', 'bgpvpns'], name: o => nameIn('networks', o.network_id) }),
  bgpvpnrouters: L('network', id => `/bgpvpn/bgpvpns/${id}/router_associations`, 'router_associations', { parent: ['bgpvpn', 'bgpvpns'], name: o => nameIn('routers', o.router_id) }),
  bgpvpnports: L('network', id => `/bgpvpn/bgpvpns/${id}/port_associations`, 'port_associations', { parent: ['bgpvpn', 'bgpvpns'], name: o => nameIn('ports', o.port_id) }),
  fwgroups: L('network', '/fwaas/firewall_groups', 'firewall_groups'),
  fwpolicies: L('network', '/fwaas/firewall_policies', 'firewall_policies'),
  fwrules: L('network', '/fwaas/firewall_rules', 'firewall_rules'),
  flowclass: L('network', '/sfc/flow_classifiers', 'flow_classifiers'),
  portchains: L('network', '/sfc/port_chains', 'port_chains'),
  ppgroups: L('network', '/sfc/port_pair_groups', 'port_pair_groups'),
  portpairs: L('network', '/sfc/port_pairs', 'port_pairs'),
  svcgraphs: L('network', '/sfc/service_graphs', 'service_graphs'),
  tapsvcs: L('network', '/taas/tap_services', 'tap_services'),
  tapflows: L('network', '/taas/tap_flows', 'tap_flows'),
  tapmirrors: L('network', '/taas/tap_mirrors', 'tap_mirrors'),
  ikepolicies: L('network', '/vpn/ikepolicies', 'ikepolicies'),
  ipsecpolicies: L('network', '/vpn/ipsecpolicies', 'ipsecpolicies'),
  vpnsvcs: L('network', '/vpn/vpnservices', 'vpnservices'),
  vpneps: L('network', '/vpn/endpoint-groups', 'endpoint_groups'),
  ipsecconns: L('network', '/vpn/ipsec-site-connections', 'ipsec_site_connections'),
  localips: L('network', '/local_ips', 'local_ips'),
  netlogs: L('network', '/log/logs', 'logs'),
  meters: L('network', '/metering/metering-labels', 'metering_labels'),
  meterrules: L('network', '/metering/metering-label-rules', 'metering_label_rules', { name: o => `${o.direction} ${o.remote_ip_prefix || o.source_ip_prefix || o.destination_ip_prefix || ''}` }),
  ndpproxies: L('network', '/ndp_proxies', 'ndp_proxies'),
  rbacs: L('network', '/rbac-policies', 'rbac_policies', { name: o => `${o.object_type} · ${o.action} · ${o.target_tenant}` }),
  sgrules: L('network', '/security-group-rules', 'security_group_rules', { name: o => ruleName(o) }),
  defsgrules: L('network', '/default-security-group-rules', 'default_security_group_rules', { name: o => ruleName(o) }),
  portfwds: L('network', id => `/floatingips/${id}/port_forwardings`, 'port_forwardings', {
    parent: ['floating_ip', 'fips'], name: o => `${o.protocol} ${o.external_port} → ${o.internal_ip_address}:${o.internal_port}`,
  }),
  conntrack: L('network', id => `/routers/${id}/conntrack_helpers`, 'conntrack_helpers', { parent: ['router', 'routers'], name: o => `${o.helper} ${o.protocol}/${o.port}` }),

  lbflavors: L('load-balancer', '/lbaas/flavors', 'flavors'),
  lbflavorprofiles: L('load-balancer', '/lbaas/flavorprofiles', 'flavorprofiles'),
  lbazprofiles: L('load-balancer', '/lbaas/availabilityzoneprofiles', 'availability_zone_profiles'),
  listeners: L('load-balancer', '/lbaas/listeners', 'listeners'),
  pools: L('load-balancer', '/lbaas/pools', 'pools'),
  healthmons: L('load-balancer', '/lbaas/healthmonitors', 'healthmonitors'),
  l7policies: L('load-balancer', '/lbaas/l7policies', 'l7policies'),
  l7rules: L('load-balancer', id => `/lbaas/l7policies/${id}/rules`, 'rules', { parent: ['l7policy', 'l7policies'], name: o => `${o.type} ${o.compare_type} ${o.value}` }),
  members: L('load-balancer', id => `/lbaas/pools/${id}/members`, 'members', { parent: ['pool', 'pools'], name: o => o.name || `${o.address}:${o.protocol_port}` }),
  amphorae: L('load-balancer', '/octavia/amphorae', 'amphorae', { name: o => `${o.role || 'amphora'} · ${o.lb_network_ip || ''}` }),

  backups: L('volume', '/backups/detail', 'backups'),
  cgs: L('volume', '/consistencygroups', 'consistencygroups'),
  cgsnaps: L('volume', '/cgsnapshots', 'cgsnapshots'),
  vgroups: L('volume', '/groups', 'groups'),
  vgroupsnaps: L('volume', '/group_snapshots', 'group_snapshots'),
  vgrouptypes: L('volume', '/group_types', 'group_types'),
  qosspecs: L('volume', '/qos-specs', 'qos_specs'),
  attachments: L('volume', '/attachments', 'attachments', { name: o => `${nameIn('volumes', o.volume_id)} → ${nameIn('servers', o.instance)}` }),
  volmessages: L('volume', '/messages', 'messages', { name: at('user_message') }),
  voltransfers: L('volume', '/volume-transfers', 'transfers'),

  imgtasks: L('image', '/tasks', 'tasks', { name: o => `${o.type} · ${o.status}` }),

  domains: L('identity', '/domains', 'domains'),
  groups: L('identity', '/groups', 'groups'),
  roles: L('identity', '/roles', 'roles'),
  regions: L('identity', '/regions', 'regions', { name: at('id') }),
  idservices: L('identity', '/services', 'services', { name: o => o.name || o.type, sub: o => o.type, real: true }),
  endpoints: L('identity', '/endpoints', 'endpoints', { name: o => `${nameIn('idservices', o.service_id)} · ${o.interface}`, sub: at('url') }),
  epgroups: L('identity', '/OS-EP-FILTER/endpoint_groups', 'endpoint_groups'),
  idpolicies: L('identity', '/policies', 'policies', { name: at('type') }),
  credentials: L('identity', '/credentials', 'credentials', { name: at('type') }),
  trusts: L('identity', '/OS-TRUST/trusts', 'trusts', { name: o => `${nameIn('users', o.trustor_user_id)} → ${nameIn('users', o.trustee_user_id)}` }),
  idlimits: L('identity', '/limits', 'limits', { name: at('resource_name') }),
  appcreds: L('identity', () => `/users/${me.userId}/application_credentials`, 'application_credentials'),
  accessrules: L('identity', () => `/users/${me.userId}/access_rules`, 'access_rules', { name: o => `${o.method} ${o.path}` }),

  recordsets: L('dns', id => `/zones/${id}/recordsets`, 'recordsets', { parent: ['zone', 'zones'], name: o => `${o.name} ${o.type}` }),
  tlds: L('dns', '/tlds', 'tlds'),
  tsigkeys: L('dns', '/tsigkeys', 'tsigkeys'),
  dnspools: L('dns', '/pools', 'pools'),
  blacklists: L('dns', '/blacklists', 'blacklists', { name: at('pattern') }),
  dnsexports: L('dns', '/zones/tasks/exports', 'exports', { name: o => `${nameIn('zones', o.zone_id)} · ${o.status}` }),
  dnsimports: L('dns', '/zones/tasks/imports', 'imports', { name: o => `${nameIn('zones', o.zone_id)} · ${o.status}` }),
  transferreqs: L('dns', '/zones/tasks/transfer_requests', 'transfer_requests', { name: at('zone_name') }),
  transferaccs: L('dns', '/zones/tasks/transfer_accepts', 'transfer_accepts', { name: o => `${o.zone_id} · ${o.status}` }),
  dnssvcs: L('dns', '/service_statuses', 'service_statuses', { name: o => `${o.service_name} · ${o.hostname}` }),
  zoneshares: L('dns', id => `/zones/${id}/shares`, 'shared_zones', { parent: ['zone', 'zones'], name: o => nameIn('projects', o.target_project_id) }),

  bmnodes: L('baremetal', '/nodes', 'nodes', { id: at('uuid') }),
  bmallocs: L('baremetal', '/allocations', 'allocations', { id: at('uuid') }),
  bmports: L('baremetal', '/ports', 'ports', { id: at('uuid'), name: at('address') }),
  bmportgroups: L('baremetal', '/portgroups', 'portgroups', { id: at('uuid') }),
  bmrules: L('baremetal', '/inspection_rules', 'inspection_rules', { id: at('uuid'), name: o => o.description || short(o.uuid) }),
  bmrunbooks: L('baremetal', '/runbooks', 'runbooks', { id: at('uuid') }),
  bmtemplates: L('baremetal', '/deploy_templates', 'deploy_templates', { id: at('uuid') }),
  bmconnectors: L('baremetal', '/volume/connectors', 'connectors', { id: at('uuid'), name: at('connector_id') }),
  bmtargets: L('baremetal', '/volume/targets', 'targets', { id: at('uuid'), name: at('volume_id') }),
  bmhistory: L('baremetal', id => `/nodes/${id}/history`, 'history', { parent: ['node', 'bmnodes'], id: at('uuid'), name: o => `${o.event_type || ''} ${o.event || ''}`.trim() }),
  bmchassis: L('baremetal', '/chassis', 'chassis', { id: at('uuid'), name: o => o.description || short(o.uuid) }),

  rps: L('placement', '/resource_providers', 'resource_providers', { id: at('uuid') }),

  secrets: L('key-manager', '/secrets', 'secrets', { id: at('secret_ref') }),
  kmrefs: { svc: 'key-manager', id: o => o.secret_ref || o.container_ref, sub: o => o.secret_ref ? 'secret' : 'container',
    fetch: async () => [...await listAll('key-manager', '/secrets', 'secrets'), ...await listAll('key-manager', '/containers', 'containers')] },
  secretstores: L('key-manager', '/secret-stores', 'secret_stores', { id: at('secret_store_ref') }),

  shares: L('shared-file-system', '/shares/detail', 'shares'),
  sharenets: L('shared-file-system', '/share-networks/detail', 'share_networks'),
  sharenetsubnets: L('shared-file-system', id => `/share-networks/${id}`, 'share_network', {
    parent: ['share_network share-network', 'sharenets'], pick: d => d?.share_network_subnets || [], name: o => o.availability_zone || 'default',
  }),
  sharetypes: L('shared-file-system', '/types', 'share_types', { query: { is_public: 'all' } }),
  sgroups: L('shared-file-system', '/share-groups/detail', 'share_groups'),
  sgtypes: L('shared-file-system', '/share-group-types', 'share_group_types', { query: { is_public: 'all' } }),
  sgsnaps: L('shared-file-system', '/share-group-snapshots/detail', 'share_group_snapshots'),
  ssnaps: L('shared-file-system', '/snapshots/detail', 'snapshots'),
  sbackups: L('shared-file-system', '/share-backups/detail', 'share_backups'),
  secsvcs: L('shared-file-system', '/security-services/detail', 'security_services'),
  sqos: L('shared-file-system', '/qos-types', 'qos_types'),
  sservers: L('shared-file-system', '/share-servers', 'share_servers', { name: at('host') }),
  sinstances: L('shared-file-system', '/share_instances', 'share_instances', { name: o => `${nameIn('shares', o.share_id)} · ${o.status}` }),
  sreplicas: L('shared-file-system', '/share-replicas/detail', 'share_replicas', { name: o => `${nameIn('shares', o.share_id)} · ${o.replica_state}` }),
  smessages: L('shared-file-system', '/messages', 'messages', { name: at('user_message') }),
  slocks: L('shared-file-system', '/resource-locks', 'resource_locks', { name: o => `${o.resource_type} · ${o.resource_action}` }),
  stransfers: L('shared-file-system', '/share-transfers', 'transfers'),
  saccess: L('shared-file-system', '/share-access-rules', 'access_list', {
    parent: ['share', 'shares'], query: id => ({ share_id: id }), name: o => `${o.access_type} ${o.access_to} · ${o.access_level}`,
  }),
  sexports: L('shared-file-system', id => `/shares/${id}/export_locations`, 'export_locations', { parent: ['share', 'shares'], name: at('path') }),

  workflows: L('workflow', '/workflows', 'workflows'),
  wfactions: L('workflow', '/actions', 'actions'),
  crons: L('workflow', '/cron_triggers', 'cron_triggers'),
  codesources: L('workflow', '/code_sources', 'code_sources'),
  dynactions: L('workflow', '/dynamic_actions', 'dynamic_actions'),
  executions: L('workflow', '/executions', 'executions', { name: o => `${o.workflow_name} · ${o.state}` }),
  wftasks: L('workflow', '/tasks', 'tasks', { name: o => `${o.name} · ${o.state}` }),
  actionexecs: L('workflow', '/action_executions', 'action_executions', { name: o => `${o.name} · ${o.state}` }),
  eventtriggers: L('workflow', '/event_triggers', 'event_triggers'),
};
for (const [k, r] of Object.entries(R)) LISTS[k] ||= { svc: r.svc, name: r.name, id: r.id, real: true };

// First match wins: n = field names, g = service group, c = command.
const RULES = [
  ['network', 'external-gateway external-network', 'networks', { only: o => o['router:external'] }],
  ['network', 'network', 'networks', { c: /^(floating ip create|router (add|remove) gateway)$/, only: o => o['router:external'] }],
  [null, 'availability-zone', 'volazs', { g: 'volume' }],
  [null, 'availability-zone', 'netazs', { g: 'network' }],
  [null, 'availability-zone', 'lbazs', { g: 'load-balancer' }],
  [null, 'availability-zone', 'shareazs', { g: 'share' }],
  [null, 'availability-zone', 'azs'],
  [null, 'domain project-domain user-domain group-domain role-domain trustee-domain trustor-domain target-project-domain', 'domains'],
  ['image', 'member', 'projects'],
  [null, 'project target-project target-project-id target_project sudo-project-id project-id project_id source-project', 'projects'],
  [null, 'user trustee trustor trustee-user trustor-user user-id', 'users'],

  ['compute', 'group', 'secgroups', { c: /security group/ }],
  ['compute', 'aggregate', 'aggregates'],
  ['compute', 'hypervisor', 'hypervisors'],
  ['compute', 'service', 'computesvcs', { c: /delete/ }],
  ['compute', 'migration', 'migrations'],
  ['compute', 'request-id', 'srvactions'],
  ['compute', 'share', 'shares'],
  ['compute', 'snapshot', 'snapshots'],
  ['compute', 'new-volume', 'volumes'],

  ['network', 'flavor flavor-id', 'netflavors'],
  ['network', 'flavor_profile service_profile', 'svcprofiles'],
  ['network', 'qos-policy qos_policy policy', 'qos'],
  ['network', 'id', 'qosrules', { c: /^network qos rule/ }],
  ['network', 'address-group remote-address-group', 'addrgroups'],
  ['network', 'address-scope', 'addrscopes'],
  ['network', 'subnet-pool subnet_pool', 'subnetpools'],
  ['network', 'network-segment network_segment', 'segments'],
  ['network', 'network_segment_range', 'segranges'],
  ['network', 'trunk', 'trunks'],
  ['network', 'parent-port fixed-port local-port logical-source-port logical-destination-port ingress egress target', 'ports'],
  ['network', 'agent dragent_id', 'dragents', { c: /^bgp/ }],
  ['network', 'agent agent_id network_agent', 'agents'],
  ['network', 'bgp-speaker bgp_speaker', 'bgpspeakers'],
  ['network', 'peer bgp_peer', 'bgppeers'],
  ['network', 'bgpvpn', 'bgpvpns'],
  ['network', 'network_association_id', 'bgpvpnnets'],
  ['network', 'router_association_id', 'bgpvpnrouters'],
  ['network', 'port_association_id', 'bgpvpnports'],
  ['network', 'firewall_group source-firewall-group destination-firewall-group', 'fwgroups'],
  ['network', 'firewall_policy ingress-firewall-policy egress-firewall-policy', 'fwpolicies'],
  ['network', 'firewall_rule firewall-rule insert-before insert-after', 'fwrules'],
  ['network', 'flow_classifier flow-classifier', 'flowclass'],
  ['network', 'port_chain', 'portchains'],
  ['network', 'port_pair_group port-pair-group', 'ppgroups'],
  ['network', 'port_pair port-pair', 'portpairs'],
  ['network', 'service_graph', 'svcgraphs'],
  ['network', 'tap_service tap-service', 'tapsvcs'],
  ['network', 'tap_flow', 'tapflows'],
  ['network', 'tap_mirror', 'tapmirrors'],
  ['network', 'ikepolicy', 'ikepolicies'],
  ['network', 'ipsecpolicy', 'ipsecpolicies'],
  ['network', 'vpnservice', 'vpnsvcs'],
  ['network', 'endpoint_group local-endpoint-group peer-endpoint-group', 'vpneps'],
  ['network', 'ipsec_site_connection', 'ipsecconns'],
  ['network', 'local-ip', 'localips'],
  ['network', 'network_log', 'netlogs'],
  ['network', 'meter', 'meters'],
  ['network', 'meter_rule_id', 'meterrules'],
  ['network', 'ndp_proxy', 'ndpproxies'],
  ['network', 'rbac_policy', 'rbacs'],
  ['network', 'rule', 'defsgrules', { c: /^default security group rule/ }],
  ['network', 'rule', 'sgrules', { c: /^security group rule/ }],
  ['network', 'group remote-group', 'secgroups'],
  ['network', 'port_forwarding_id', 'portfwds'],
  ['network', 'fixed-port-id', 'ports'],
  ['network', 'device-id', 'servers'],
  ['network', 'rbac_object', null, { by: ['type', { network: 'networks', qos_policy: 'qos', security_group: 'secgroups', address_scope: 'addrscopes', subnetpool: 'subnetpools', address_group: 'addrgroups' }] }],
  ['network', 'resource', null, { by: ['resource-type', { security_group: 'secgroups', firewall_group: 'fwgroups' }] }],
  ['network', 'conntrack_helper_id', 'conntrack'],

  ['load-balancer', 'flavor', 'lbflavors'],
  ['load-balancer', 'flavorprofile', 'lbflavorprofiles'],
  ['load-balancer', 'availabilityzoneprofile', 'lbazprofiles'],
  ['load-balancer', 'pool default-pool redirect-pool', 'pools'],
  ['load-balancer', 'listener', 'listeners'],
  ['load-balancer', 'health_monitor', 'healthmons'],
  ['load-balancer', 'l7policy', 'l7policies'],
  ['load-balancer', 'l7rule', 'l7rules'],
  ['load-balancer', 'member', 'members', { c: /^loadbalancer member/ }],
  ['load-balancer', 'amphora-id', 'amphorae'],
  ['load-balancer', 'vip-network-id', 'networks'],
  ['load-balancer', 'vip-subnet-id subnet-id', 'subnets'],
  ['load-balancer', 'vip-port-id', 'ports'],
  ['load-balancer', 'vip-qos-policy-id', 'qos'],
  ['load-balancer', 'vip-sg-id', 'secgroups'],
  ['load-balancer', 'compute-id', 'servers'],
  ['load-balancer', 'image-id', 'images'],

  ['volume', 'type volume-type', 'voltypes'],
  ['volume', 'backup', 'backups'],
  ['volume', 'consistency-group source', 'cgs'],
  ['volume', 'snapshot consistency-group-snapshot', 'cgsnaps', { c: /^consistency group/ }],
  ['volume', 'snapshot group-snapshot', 'vgroupsnaps', { c: /^volume group/ }],
  ['volume', 'group source-group volume-group', 'vgroups'],
  ['volume', 'group-type volume-group-type', 'vgrouptypes'],
  ['volume', 'qos-spec', 'qosspecs'],
  ['volume', 'attachment', 'attachments'],
  ['volume', 'message', 'volmessages'],
  ['volume', 'transfer-request', 'voltransfers'],
  ['volume', 'snapshot', 'snapshots'],
  ['volume', 'new-volume volume-id', 'volumes'],

  ['image', 'kernel-id ramdisk-id', 'images'],
  ['image', 'instance-id', 'servers'],
  ['image', 'task', 'imgtasks'],

  ['identity', 'group', 'groups', { c: /^(group |role |user list)/ }],
  ['identity', 'role implied-role', 'roles'],
  ['identity', 'region parent-region', 'regions'],
  ['identity', 'service', 'idservices'],
  ['identity', 'endpoint', 'endpoints'],
  ['identity', 'endpoint-group endpointgroup', 'epgroups'],
  ['identity', 'policy', 'idpolicies'],
  ['identity', 'credential', 'credentials'],
  ['identity', 'trust', 'trusts'],
  ['identity', 'limit-id', 'idlimits'],
  ['identity', 'application-credential', 'appcreds'],
  ['identity', 'access-rule', 'accessrules'],
  ['identity', 'parent', 'projects'],

  ['dns', 'recordset', 'recordsets'],
  ['dns', 'tld', 'tlds'],
  ['dns', 'tsigkey', 'tsigkeys'],
  ['dns', 'pool', 'dnspools'],
  ['dns', 'blacklist', 'blacklists'],
  ['dns', 'export', 'dnsexports'],
  ['dns', 'import', 'dnsimports'],
  ['dns', 'request transfer-id', 'transferreqs'],
  ['dns', 'accept', 'transferaccs'],
  ['dns', 'service', 'dnssvcs'],
  ['dns', 'share', 'zoneshares'],
  ['dns', 'floatingip', 'fips'],
  ['dns', 'resource-id', null, { by: ['scope', { pool: 'dnspools', zone: 'zones' }] }],

  ['baremetal', 'node candidate-node parent-node', 'bmnodes'],
  ['baremetal', 'allocation', 'bmallocs'],
  ['baremetal', 'port', 'bmports'],
  ['baremetal', 'port-group port_group', 'bmportgroups'],
  ['baremetal', 'rule', 'bmrules'],
  ['baremetal', 'runbook', 'bmrunbooks'],
  ['baremetal', 'template', 'bmtemplates'],
  ['baremetal', 'volume_connector', 'bmconnectors'],
  ['baremetal', 'volume_target', 'bmtargets'],
  ['baremetal', 'chassis-uuid', 'bmchassis'],
  ['baremetal', 'instance-uuid', 'servers'],
  ['baremetal', 'vif', 'ports'],
  ['baremetal', 'volume-id', 'volumes'],
  ['baremetal', 'event', 'bmhistory'],

  ['placement', 'uuid in-tree parent-provider provider', 'rps'],
  ['placement', 'aggregate member-of', 'aggsuuid'],

  ['key-manager', 'URI', 'kmrefs'],
  ['key-manager', 'secret', 'secrets', { c: /^(?!secret container create)/ }],
  ['key-manager', 'secret-store', 'secretstores'],
  ['object-store', 'container', 'swift', { c: /^(?!container create)/ }],
  ['s3', 'bucket', 's3', { c: /^(?!s3 bucket create)/ }],

  ['share', 'share', 'shares'],
  ['share', 'share-network share_network new-share-network', 'sharenets'],
  ['share', 'share-network-subnet subnet', 'sharenetsubnets'],
  ['share', 'share-type share_type new-share-type', 'sharetypes'],
  ['share', 'share-group share_group', 'sgroups'],
  ['share', 'share-group-type share_group_type', 'sgtypes'],
  ['share', 'snapshot', 'sgsnaps', { c: /^share group/ }],
  ['share', 'source-share-group-snapshot', 'sgsnaps'],
  ['share', 'snapshot snapshot-id', 'ssnaps'],
  ['share', 'backup', 'sbackups'],
  ['share', 'security-service security_service new-security-service current-security-service', 'secsvcs'],
  ['share', 'qos_type', 'sqos'],
  ['share', 'share-server share_server source-share-server', 'sservers'],
  ['share', 'instance', 'sinstances'],
  ['share', 'replica', 'sreplicas'],
  ['share', 'message', 'smessages'],
  ['share', 'lock', 'slocks'],
  ['share', 'transfer', 'stransfers'],
  ['share', 'id', 'saccess', { c: /^share access/ }],
  ['share', 'export_location export-location', 'sexports'],
  ['share', 'resource', null, { c: /^share lock/, by: ['resource_type', { share: 'shares', snapshot: 'ssnaps' }] }],
  ['share', 'resource', 'shares', { c: /^share transfer/ }],
  ['share', 'neutron-net-id', 'networks'],
  ['share', 'neutron-subnet-id', 'subnets'],

  ['workflow', 'workflow workflow_identifier workflow-id workflow_id', 'workflows'],
  ['workflow', 'identifier', 'workflows', { c: /^workflow/ }],
  ['workflow', 'identifier', 'dynactions', { c: /^dynamic action/ }],
  ['workflow', 'identifier code-source code_source', 'codesources'],
  ['workflow', 'action', 'wfactions'],
  ['workflow', 'name', 'wfactions', { c: /^action (definition definition|execution run)/ }],
  ['workflow', 'id', 'wfactions', { c: /^action definition/ }],
  ['workflow', 'id action_execution', 'actionexecs', { c: /^action execution/ }],
  ['workflow', 'id task task_execution_id', 'wftasks', { c: /^task execution|^action execution/ }],
  ['workflow', 'id', 'executions', { c: /^workflow execution/ }],
  ['workflow', 'id', 'workflows', { c: /^workflow update/ }],
  ['workflow', 'execution workflow_execution', 'executions'],
  ['workflow', 'cron_trigger', 'crons'],
  ['workflow', 'task', 'wftasks'],
  ['workflow', 'id', 'codesources', { c: /^code source update/ }],
  ['workflow', 'resource_id', null, { by: ['resource_type', { workflow: 'workflows', workflows: 'workflows', event_trigger: 'eventtriggers', event_triggers: 'eventtriggers' }] }],
  ['workflow', 'event_trigger event_trigger_id', 'eventtriggers'],

  [null, 'server', 'servers', { notG: 'share' }],
  [null, 'flavor', 'flavors', { g: 'compute' }],
  [null, 'image', 'images'],
  [null, 'volume', 'volumes', { notG: 'common' }],
  [null, 'network', 'networks', { notG: 'common' }],
  [null, 'subnet', 'subnets', { notG: 'share' }],
  [null, 'router', 'routers'],
  [null, 'port', 'ports'],
  [null, 'security-group security_group', 'secgroups'],
  [null, 'keypair key-name', 'keypairs'],
  [null, 'server-group', 'servergroups'],
  [null, 'floating_ip floating-ip', 'fips'],
  [null, 'load_balancer loadbalancer', 'lbs'],
  [null, 'zone', 'zones', { g: 'dns' }],
].map(([g, names, key, o = {}]) => ({ g: g || o.g, names: new Set(names.split(' ')), key, ...o }));

const defined = new Set();
const nameIn = (k, id) => {
  if (!id) return '';
  const l = LISTS[k];
  const o = (peek(k) || []).find(x => l.id?.(x) === id || x.id === id);
  return o ? (l.name || at('name'))(o) || short(id) : short(id);
};
const ruleName = o => [o.direction, o.ethertype, o.protocol || 'any', o.port_range_min != null ? `${o.port_range_min}-${o.port_range_max}` : '', o.remote_ip_prefix || ''].filter(Boolean).join(' ');

function ensure(key, l, pid) {
  const k = pid === undefined ? key : `${key}@${pid}`;
  if (!defined.has(k) && !R[key] && key !== 'azs') {
    defined.add(k);
    define(k, {
      fetch: l.fetch || (async () => {
        const path = typeof l.path === 'function' ? l.path(pid) : l.path;
        const query = typeof l.query === 'function' ? l.query(pid) : l.query;
        if (l.pick) return l.pick((await os.get(l.svc, path))?.[l.key]);
        return listAll(l.svc, path, l.key, query);
      }),
    });
  }
  return k;
}

function resolve(l, get) {
  const [fields, parentKey] = l.parent;
  const v = fields.split(' ').map(get).find(x => x && x.length);
  const raw = Array.isArray(v) ? v[0] : v;
  if (!raw) return null;
  const pl = LISTS[parentKey];
  const o = (peek(parentKey) || []).find(x => (pl.id || at('id'))(x) === raw || (pl.name || at('name'))(x) === raw);
  return o ? (pl.id || at('id'))(o) : raw;
}

export function pickFor(item, group, cmd, get = () => undefined) {
  if (item.kind === 'bool') return null;
  const rule = RULES.find(r => r.names.has(item.name) && (!r.g || r.g === group) && (!r.notG || r.notG !== group) && (!r.c || r.c.test(cmd || '')));
  if (!rule) return null;
  const keyNow = () => {
    if (!rule.by) return rule.key;
    const v = get(rule.by[0]);
    return rule.by[1][String((Array.isArray(v) ? v[0] : v) || '').toLowerCase()] || null;
  };
  const usable = k => k && me.services.includes(LISTS[k].svc);
  if (!rule.by && !usable(rule.key)) return null;
  const byId = /\bID\b|UUID/.test(item.help || '') && !/name/i.test(item.help || '');
  const current = () => {
    const key = keyNow();
    if (!usable(key)) return null;
    const l = LISTS[key];
    if (!l.parent) return { l, k: ensure(key, l) };
    const [, parentKey] = l.parent;
    if (!R[parentKey]) ensure(parentKey, LISTS[parentKey]);
    load(parentKey).catch(() => {});
    const pid = resolve(l, get);
    return pid ? { l, k: ensure(key, l, pid) } : null;
  };
  return {
    key: rule.key,
    load: () => {
      const c = current();
      return c ? load(c.k).catch(() => {}) : Promise.resolve();
    },
    loading: () => { const c = current(); return !!c && peek(c.k) === undefined; },
    options: () => {
      const c = current();
      return c ? toOptions(c.l, peek(c.k) || [], byId, rule.only) : [];
    },
  };
}

function toOptions(l, all, byId, only) {
  const id = l.id || at('id');
  const name = l.name || at('name');
  const items = only ? all.filter(only) : all;
  const count = {};
  for (const o of items) count[name(o)] = (count[name(o)] || 0) + 1;
  const seen = new Set();
  const out = [];
  for (const o of items) {
    const n = name(o), i = id(o) ?? n;
    if (seen.has(i)) continue;
    seen.add(i);
    out.push({
      value: !byId && (l.real || !l.name) && n && count[n] === 1 ? n : i,
      label: n || short(i), sub: l.sub ? l.sub(o) : (i !== n ? i : ''),
      meta: typeof o === 'object' && (o.status || o.provisioning_status) ? pretty(o.status || o.provisioning_status) : '',
    });
  }
  return out;
}
