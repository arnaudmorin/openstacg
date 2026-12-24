import { listAll, os, objects } from './api.js';
import { define, load, peek, refresh } from './store.js';
import { h, status, tone, bytes, ago, short, pretty, copyable } from './dom.js';

export const me = { projectId: '', services: [] };
export const scope = { all: sessionStorage.getItem('all-projects') === '1' };

const nameCell = (name, id) => h('div', { class: 'name-cell' },
  h('span', null, name ? copyable(name) : h('span', { class: 'faint' }, short(id) || '—')), id && copyable(id, id, 'sub'));

export function nameOf(key, id) {
  if (!id) return '';
  const o = (peek(key) || []).find(x => R[key].id(x) === id);
  return o ? (R[key].name(o) || short(id)) : short(id);
}

export const gib = n => n == null ? '' : `${n} GiB`;
const yes = v => v ? 'Yes' : 'No';

function serverAddrs(o) {
  const out = [];
  for (const addrs of Object.values(o.addresses || {})) {
    for (const a of addrs) out[a['OS-EXT-IPS:type'] === 'floating' ? 'unshift' : 'push'](a.addr);
  }
  return out;
}

function deviceName(p) {
  if (!p.device_id) return '';
  if (p.device_owner?.startsWith('compute:')) return nameOf('servers', p.device_id);
  if (p.device_owner?.startsWith('network:router')) return nameOf('routers', p.device_id);
  return short(p.device_id);
}

const bucketLink = (key, o) => h('a', { href: `#/${key}/${encodeURIComponent(o.name)}` }, o.name);
const refID = key => o => String(o[key] || '').split('/').pop();

const busyStatus = o => tone(o.status) === 'busy';
export const nodeBusy = o => !!o.target_power_state || tone(o.provision_state) === 'busy';
export const migrating = o => /^(accepted|queued|preparing|pre-migrating|running|post-migrating|migrating|confirming|reverting)$/.test(o.status);
export function upDown(state, forced) {
  const el = status(state, forced && 'forced');
  if (el) el.className = 'st ' + (state === 'up' ? 'ok' : 'err');
  return el;
}

export const isLive = state => /^(RUNNING|RUNNING_DELAYED|DELAYED|WAITING|IDLE)$/.test(state);
export function wfState(state) {
  const el = status(state);
  if (isLive(state)) el.className = 'st busy';
  return el;
}
// Mistral, Manila and Barbican dates are UTC without saying so.
export const utc = s => s && s.replace(' ', 'T').replace(/(Z|[+-]\d\d:?\d\d)?$/, z => z || 'Z');

export const R = {
  servers: {
    title: 'Servers', one: 'server', create: 'Launch server', svc: 'compute', noun: 'server', path: '/servers', list: '/servers/detail', key: 'servers', item: 'server',
    all: { all_tenants: 'true' }, proj: o => o.tenant_id,
    cols: [
      { t: 'Name', v: o => nameCell(o.name, o.id), s: o => o.name },
      { t: 'Status', v: o => status(o.status, o['OS-EXT-STS:task_state']), s: o => o.status },
      { t: 'Addresses', v: o => serverAddrs(o).join(', '), s: o => serverAddrs(o)[0] },
      { t: 'Image', v: o => o.image?.id ? nameOf('images', o.image.id) : h('span', { class: 'faint' }, 'Volume'), s: o => nameOf('images', o.image?.id) },
      { t: 'Flavor', v: o => o.flavor?.original_name || nameOf('flavors', o.flavor?.id), s: o => o.flavor?.original_name },
      { t: 'Created', v: o => ago(o.created), s: o => o.created },
    ],
    transient: o => tone(o.status, o['OS-EXT-STS:task_state']) === 'busy',
  },
  flavors: {
    title: 'Flavors', one: 'flavor', svc: 'compute', noun: 'flavor', path: '/flavors', list: '/flavors/detail', key: 'flavors', item: 'flavor',
    cols: [
      { t: 'Name', v: o => nameCell(o.name, o.id), s: o => o.name },
      { t: 'vCPUs', v: o => o.vcpus, s: o => o.vcpus, cls: 'num' },
      { t: 'RAM', v: o => bytes(o.ram * 1048576), s: o => o.ram, cls: 'num' },
      { t: 'Disk', v: o => gib(o.disk), s: o => o.disk, cls: 'num' },
      { t: 'Ephemeral', v: o => o['OS-FLV-EXT-DATA:ephemeral'] ? gib(o['OS-FLV-EXT-DATA:ephemeral']) : '', s: o => o['OS-FLV-EXT-DATA:ephemeral'], cls: 'num' },
      { t: 'Public', v: o => yes(o['os-flavor-access:is_public']), s: o => o['os-flavor-access:is_public'] },
    ],
    sort: (a, b) => a.vcpus - b.vcpus || a.ram - b.ram || a.disk - b.disk,
  },
  keypairs: {
    title: 'Keypairs', one: 'keypair', svc: 'compute', noun: 'keypair', path: '/os-keypairs', key: 'keypairs', item: 'keypair',
    unwrap: k => k.keypair, idKey: 'name',
    cols: [
      { t: 'Name', v: o => o.name, s: o => o.name },
      { t: 'Type', v: o => o.type, s: o => o.type },
      { t: 'Fingerprint', v: o => h('span', { class: 'mono' }, o.fingerprint), s: o => o.fingerprint },
    ],
  },
  servergroups: {
    title: 'Server groups', one: 'server group', svc: 'compute', noun: 'server group', path: '/os-server-groups', key: 'server_groups', item: 'server_group',
    all: { all_projects: 'true' }, proj: o => o.project_id,
    cols: [
      { t: 'Name', v: o => nameCell(o.name, o.id), s: o => o.name },
      { t: 'Policy', v: o => pretty(o.policy || o.policies?.[0] || ''), s: o => o.policy },
      { t: 'Members', v: o => (o.members || []).length, s: o => (o.members || []).length, cls: 'num' },
    ],
  },
  images: {
    title: 'Images', one: 'image', svc: 'image', noun: 'image', path: '/images', key: 'images', query: { limit: 1000 },
    all: { visibility: 'all' }, proj: o => o.owner,
    cols: [
      { t: 'Name', v: o => nameCell(o.name, o.id), s: o => o.name },
      { t: 'Status', v: o => status(o.status), s: o => o.status },
      { t: 'OS', v: o => [o.os_distro, o.os_version].filter(Boolean).join(' '), s: o => o.os_distro },
      { t: 'Size', v: o => bytes(o.size), s: o => o.size, cls: 'num' },
      { t: 'Format', v: o => o.disk_format, s: o => o.disk_format },
      { t: 'Visibility', v: o => pretty(o.visibility || ''), s: o => o.visibility },
      { t: 'Created', v: o => ago(o.created_at), s: o => o.created_at },
    ],
    transient: busyStatus,
  },
  volumes: {
    title: 'Volumes', one: 'volume', svc: 'volume', noun: 'volume', path: '/volumes', list: '/volumes/detail', key: 'volumes', item: 'volume',
    all: { all_tenants: 'true' }, proj: o => o['os-vol-tenant-attr:tenant_id'],
    cols: [
      { t: 'Name', v: o => nameCell(o.name, o.id), s: o => o.name },
      { t: 'Status', v: o => status(o.status), s: o => o.status },
      { t: 'Size', v: o => gib(o.size), s: o => o.size, cls: 'num' },
      { t: 'Type', v: o => o.volume_type, s: o => o.volume_type },
      { t: 'Bootable', v: o => yes(o.bootable === 'true' || o.bootable === true), s: o => o.bootable },
      { t: 'Attached to', v: o => (o.attachments || []).map(a => nameOf('servers', a.server_id) + (a.device ? ' on ' + a.device : '')).join(', '), s: o => o.attachments?.[0]?.server_id },
    ],
    transient: busyStatus,
  },
  snapshots: {
    title: 'Snapshots', one: 'snapshot', svc: 'volume', noun: 'volume snapshot', path: '/snapshots', list: '/snapshots/detail', key: 'snapshots', item: 'snapshot',
    all: { all_tenants: 'true' }, proj: o => o['os-extended-snapshot-attributes:project_id'],
    cols: [
      { t: 'Name', v: o => nameCell(o.name, o.id), s: o => o.name },
      { t: 'Status', v: o => status(o.status), s: o => o.status },
      { t: 'Size', v: o => gib(o.size), s: o => o.size, cls: 'num' },
      { t: 'Volume', v: o => nameOf('volumes', o.volume_id), s: o => o.volume_id },
      { t: 'Created', v: o => ago(o.created_at), s: o => o.created_at },
    ],
    transient: busyStatus,
  },
  backups: {
    title: 'Backups', one: 'backup', svc: 'volume', noun: 'volume backup', path: '/backups', list: '/backups/detail', key: 'backups', item: 'backup',
    all: { all_tenants: 'true' }, proj: o => o['os-backup-project-attr:project_id'],
    cols: [
      { t: 'Name', v: o => nameCell(o.name, o.id), s: o => o.name },
      { t: 'Status', v: o => status(o.status), s: o => o.status },
      { t: 'Size', v: o => gib(o.size), s: o => o.size, cls: 'num' },
      { t: 'Volume', v: o => nameOf('volumes', o.volume_id), s: o => nameOf('volumes', o.volume_id) },
      { t: 'Incremental', v: o => yes(o.is_incremental), s: o => o.is_incremental },
      { t: 'Created', v: o => ago(utc(o.created_at)), s: o => o.created_at },
    ],
    transient: busyStatus,
  },
  voltypes: {
    title: 'Volume types', one: 'volume type', svc: 'volume', noun: 'volume type', path: '/types', key: 'volume_types', item: 'volume_type', query: { is_public: 'None' },
    cols: [
      { t: 'Name', v: o => nameCell(o.name, o.id), s: o => o.name },
      { t: 'Description', v: o => o.description, s: o => o.description },
      { t: 'Public', v: o => yes(o.is_public), s: o => o.is_public },
      { t: 'Extra specs', v: o => Object.entries(o.extra_specs || {}).map(([k, v]) => `${k}=${v}`).join(', ') },
    ],
  },
  shares: {
    title: 'Shares', one: 'share', svc: 'shared-file-system', noun: 'share', path: '/shares', list: '/shares/detail', key: 'shares', item: 'share',
    preset: { share_proto: 'NFS' }, names: ['sharenets'],
    all: { all_tenants: 1 }, proj: o => o.project_id,
    cols: [
      { t: 'Name', v: o => nameCell(o.name, o.id), s: o => o.name },
      { t: 'Status', v: o => status(o.status), s: o => o.status },
      { t: 'Size', v: o => gib(o.size), s: o => o.size, cls: 'num' },
      { t: 'Protocol', v: o => o.share_proto, s: o => o.share_proto },
      { t: 'Type', v: o => o.share_type_name, s: o => o.share_type_name },
      { t: 'Network', v: o => nameOf('sharenets', o.share_network_id), s: o => nameOf('sharenets', o.share_network_id) },
      { t: 'Created', v: o => ago(utc(o.created_at)), s: o => o.created_at },
    ],
    transient: busyStatus,
  },
  ssnaps: {
    title: 'Share snapshots', one: 'share snapshot', svc: 'shared-file-system', noun: 'share snapshot', path: '/snapshots', list: '/snapshots/detail', key: 'snapshots', item: 'snapshot',
    names: ['shares'], all: { all_tenants: 1 }, proj: o => o.project_id,
    cols: [
      { t: 'Name', v: o => nameCell(o.name, o.id), s: o => o.name },
      { t: 'Status', v: o => status(o.status), s: o => o.status },
      { t: 'Size', v: o => gib(o.share_size), s: o => o.share_size, cls: 'num' },
      { t: 'Share', v: o => nameOf('shares', o.share_id), s: o => nameOf('shares', o.share_id) },
      { t: 'Created', v: o => ago(utc(o.created_at)), s: o => o.created_at },
    ],
    transient: busyStatus,
  },
  sharenets: {
    title: 'Share networks', one: 'share network', svc: 'shared-file-system', noun: 'share network', path: '/share-networks', list: '/share-networks/detail', key: 'share_networks', item: 'share_network',
    all: { all_tenants: 1 }, proj: o => o.project_id,
    cols: [
      { t: 'Name', v: o => nameCell(o.name, o.id), s: o => o.name },
      { t: 'Status', v: o => status(o.status), s: o => o.status },
      { t: 'Networks', v: o => (o.share_network_subnets || []).map(s => nameOf('networks', s.neutron_net_id)).filter(Boolean).join(', ') },
      { t: 'Description', v: o => o.description, s: o => o.description },
      { t: 'Created', v: o => ago(utc(o.created_at)), s: o => o.created_at },
    ],
  },
  networks: {
    title: 'Networks', one: 'network', svc: 'network', noun: 'network', path: '/networks', key: 'networks', item: 'network',
    cols: [
      { t: 'Name', v: o => nameCell(o.name, o.id), s: o => o.name },
      { t: 'Status', v: o => status(o.status), s: o => o.status },
      { t: 'Subnets', v: o => (o.subnets || []).map(id => (peek('subnets') || []).find(s => s.id === id)?.cidr || short(id)).join(', ') },
      { t: 'External', v: o => yes(o['router:external']), s: o => o['router:external'] },
      { t: 'Shared', v: o => yes(o.shared), s: o => o.shared },
      { t: 'MTU', v: o => o.mtu, s: o => o.mtu, cls: 'num' },
    ],
  },
  subnets: {
    title: 'Subnets', one: 'subnet', svc: 'network', noun: 'subnet', path: '/subnets', key: 'subnets', item: 'subnet',
    cols: [
      { t: 'Name', v: o => nameCell(o.name, o.id), s: o => o.name },
      { t: 'CIDR', v: o => h('span', { class: 'mono' }, o.cidr), s: o => o.cidr },
      { t: 'Network', v: o => nameOf('networks', o.network_id), s: o => nameOf('networks', o.network_id) },
      { t: 'Gateway', v: o => o.gateway_ip, s: o => o.gateway_ip },
      { t: 'DHCP', v: o => yes(o.enable_dhcp), s: o => o.enable_dhcp },
    ],
  },
  routers: {
    title: 'Routers', one: 'router', svc: 'network', noun: 'router', path: '/routers', key: 'routers', item: 'router',
    cols: [
      { t: 'Name', v: o => nameCell(o.name, o.id), s: o => o.name },
      { t: 'Status', v: o => status(o.status), s: o => o.status },
      { t: 'External network', v: o => nameOf('networks', o.external_gateway_info?.network_id), s: o => o.external_gateway_info?.network_id },
      { t: 'External IP', v: o => (o.external_gateway_info?.external_fixed_ips || []).map(i => i.ip_address).join(', ') },
    ],
  },
  ports: {
    title: 'Ports', one: 'port', svc: 'network', noun: 'port', path: '/ports', key: 'ports', item: 'port',
    cols: [
      { t: 'Name', v: o => nameCell(o.name, o.id), s: o => o.name },
      { t: 'Status', v: o => status(o.status), s: o => o.status },
      { t: 'Network', v: o => nameOf('networks', o.network_id), s: o => nameOf('networks', o.network_id) },
      { t: 'Fixed IPs', v: o => (o.fixed_ips || []).map(i => i.ip_address).join(', '), s: o => o.fixed_ips?.[0]?.ip_address },
      { t: 'MAC', v: o => o.mac_address, s: o => o.mac_address },
      { t: 'Owner', v: o => o.device_owner, s: o => o.device_owner },
      { t: 'Device', v: deviceName, s: deviceName },
    ],
    search: o => [o.network_id, ...(o.fixed_ips || []).flatMap(i => [i.subnet_id, nameOf('subnets', i.subnet_id), i.ip_address]), o.device_id],
  },
  secgroups: {
    title: 'Security groups', one: 'security group', svc: 'network', noun: 'security group', path: '/security-groups', key: 'security_groups', item: 'security_group',
    cols: [
      { t: 'Name', v: o => nameCell(o.name, o.id), s: o => o.name },
      { t: 'Description', v: o => o.description, s: o => o.description },
      { t: 'Rules', v: o => (o.security_group_rules || []).length, s: o => (o.security_group_rules || []).length, cls: 'num' },
    ],
  },
  fips: {
    title: 'Floating IPs', one: 'floating IP', svc: 'network', noun: 'floating ip', path: '/floatingips', key: 'floatingips', item: 'floatingip',
    nameKey: 'floating_ip_address',
    cols: [
      { t: 'Address', v: o => nameCell(o.floating_ip_address, o.id), s: o => o.floating_ip_address },
      { t: 'Status', v: o => status(o.status), s: o => o.status },
      { t: 'Fixed IP', v: o => o.fixed_ip_address, s: o => o.fixed_ip_address },
      { t: 'Attached to', v: o => o.port_details?.device_id ? nameOf('servers', o.port_details.device_id) : '', s: o => o.port_details?.device_id },
      { t: 'Network', v: o => nameOf('networks', o.floating_network_id), s: o => o.floating_network_id },
    ],
  },
  lbs: {
    title: 'Load balancers', one: 'load balancer', svc: 'load-balancer', noun: 'loadbalancer', path: '/lbaas/loadbalancers', key: 'loadbalancers', item: 'loadbalancer',
    cols: [
      { t: 'Name', v: o => nameCell(o.name, o.id), s: o => o.name },
      { t: 'Provisioning', v: o => status(o.provisioning_status), s: o => o.provisioning_status },
      { t: 'Operating', v: o => status(o.operating_status), s: o => o.operating_status },
      { t: 'VIP', v: o => o.vip_address, s: o => o.vip_address },
    ],
    transient: o => tone(o.provisioning_status) === 'busy',
    del: { flags: ['--cascade'], text: 'Its listeners, pools and members are deleted too. This cannot be undone.' },
  },
  secrets: {
    title: 'Secrets', one: 'secret', svc: 'key-manager', noun: 'secret', path: '/secrets', key: 'secrets',
    id: refID('secret_ref'),
    cols: [
      { t: 'Name', v: o => nameCell(o.name, refID('secret_ref')(o)), s: o => o.name },
      { t: 'Status', v: o => status(o.status), s: o => o.status },
      { t: 'Type', v: o => pretty(o.secret_type || ''), s: o => o.secret_type },
      { t: 'Expires', v: o => o.expiration ? new Date(utc(o.expiration)).toLocaleString() : 'Never', s: o => o.expiration },
      { t: 'Created', v: o => ago(utc(o.created)), s: o => o.created },
    ],
  },
  containers: {
    title: 'Secret containers', one: 'secret container', svc: 'key-manager', noun: 'secret container', path: '/containers', key: 'containers',
    id: refID('container_ref'),
    cols: [
      { t: 'Name', v: o => nameCell(o.name, refID('container_ref')(o)), s: o => o.name },
      { t: 'Status', v: o => status(o.status), s: o => o.status },
      { t: 'Type', v: o => pretty(o.type || ''), s: o => o.type },
      { t: 'Secrets', v: o => (o.secret_refs || []).length, s: o => (o.secret_refs || []).length, cls: 'num' },
      { t: 'Created', v: o => ago(utc(o.created)), s: o => o.created },
    ],
  },
  zones: {
    title: 'Zones', one: 'zone', svc: 'dns', noun: 'zone', path: '/zones', key: 'zones',
    cols: [
      { t: 'Name', v: o => nameCell(o.name, o.id), s: o => o.name },
      { t: 'Status', v: o => status(o.status, o.action !== 'NONE' && o.status === 'PENDING' ? o.action : null), s: o => o.status },
      { t: 'Email', v: o => o.email, s: o => o.email },
      { t: 'TTL', v: o => o.ttl, s: o => o.ttl, cls: 'num' },
      { t: 'Serial', v: o => o.serial, s: o => o.serial, cls: 'num' },
    ],
    transient: o => o.status === 'PENDING',
  },
  workflows: {
    title: 'Workflows', one: 'workflow', svc: 'workflow', noun: 'workflow', path: '/workflows', key: 'workflows',
    query: { fields: 'id,name,namespace,project_id,tags,input,scope,created_at,updated_at' },
    all: { all_projects: 'true' }, proj: o => o.project_id, hide: ['definition'],
    cols: [
      { t: 'Name', v: o => nameCell(o.name, o.id), s: o => o.name },
      { t: 'Namespace', v: o => o.namespace, s: o => o.namespace },
      { t: 'Input', v: o => o.input, s: o => o.input },
      { t: 'Scope', v: o => pretty(o.scope || ''), s: o => o.scope },
      { t: 'Created', v: o => ago(utc(o.created_at)), s: o => o.created_at },
    ],
  },
  executions: {
    title: 'Executions', one: 'execution', create: 'Run workflow', svc: 'workflow', noun: 'workflow execution', path: '/executions', key: 'executions',
    query: {
      fields: 'id,workflow_id,workflow_name,workflow_namespace,project_id,description,task_execution_id,root_execution_id,state,state_info,created_at,updated_at',
      sort_keys: 'created_at', sort_dirs: 'desc',
    },
    all: { all_projects: 'true' }, proj: o => o.project_id,
    latest: 100, nameKey: 'workflow_name', hide: ['input', 'output'],
    cols: [
      { t: 'Workflow', v: o => nameCell(o.workflow_name, o.id), s: o => o.workflow_name },
      { t: 'State', v: o => wfState(o.state), s: o => o.state },
      { t: 'Description', v: o => o.description, s: o => o.description },
      { t: 'Created', v: o => ago(utc(o.created_at)), s: o => o.created_at },
      { t: 'Updated', v: o => ago(utc(o.updated_at)), s: o => o.updated_at },
    ],
    transient: o => isLive(o.state),
  },
  swift: {
    title: 'Swift containers', one: 'container', many: 'containers', svc: 'object-store', noun: 'container', store: true, idKey: 'name', fetch: () => objects.containers('swift'),
    cols: [
      { t: 'Name', v: o => bucketLink('swift', o), s: o => o.name },
      { t: 'Objects', v: o => o.count.toLocaleString(), s: o => o.count, cls: 'num' },
      { t: 'Size', v: o => bytes(o.bytes), s: o => o.bytes, cls: 'num' },
      { t: 'Modified', v: o => ago(utc(o.modified)), s: o => o.modified },
    ],
  },
  s3: {
    title: 'S3 buckets', one: 'bucket', many: 'buckets', svc: 's3', noun: 's3 bucket', store: true, idKey: 'name', fetch: () => objects.containers('s3'),
    fix: e => e.status === 412 && { label: 'Create S3 keys', command: 'ec2 credentials create' },
    cols: [
      { t: 'Name', v: o => bucketLink('s3', o), s: o => o.name },
      { t: 'Created', v: o => ago(o.modified), s: o => o.modified },
    ],
  },
  hypervisors: {
    title: 'Hypervisors', one: 'hypervisor', svc: 'compute', noun: 'hypervisor', path: '/os-hypervisors', list: '/os-hypervisors/detail', key: 'hypervisors', item: 'hypervisor',
    nameKey: 'hypervisor_hostname', fixed: true,
    cols: [
      { t: 'Name', v: o => nameCell(o.hypervisor_hostname, o.id), s: o => o.hypervisor_hostname },
      { t: 'State', v: o => upDown(o.state), s: o => o.state },
      { t: 'Status', v: o => status(o.status), s: o => o.status },
      { t: 'Type', v: o => o.hypervisor_type, s: o => o.hypervisor_type },
      { t: 'Address', v: o => o.host_ip, s: o => o.host_ip },
    ],
  },
  computesvcs: {
    title: 'Compute services', one: 'compute service', svc: 'compute', noun: 'compute service', path: '/os-services', key: 'services',
    name: o => `${o.binary} on ${o.host}`, fixed: true, listOnly: true,
    cols: [
      { t: 'Service', v: o => nameCell(o.binary, o.id), s: o => o.binary },
      { t: 'Host', v: o => o.host, s: o => o.host },
      { t: 'Zone', v: o => o.zone, s: o => o.zone },
      { t: 'State', v: o => upDown(o.state, o.forced_down), s: o => o.state },
      { t: 'Status', v: o => status(o.status), s: o => o.status },
      { t: 'Last seen', v: o => ago(utc(o.updated_at)), s: o => o.updated_at },
    ],
  },
  aggregates: {
    title: 'Aggregates', one: 'aggregate', svc: 'compute', noun: 'aggregate', path: '/os-aggregates', key: 'aggregates', item: 'aggregate',
    id: o => String(o.id),
    cols: [
      { t: 'Name', v: o => nameCell(o.name, String(o.id)), s: o => o.name },
      { t: 'Zone', v: o => o.availability_zone, s: o => o.availability_zone },
      { t: 'Hosts', v: o => (o.hosts || []).length, s: o => (o.hosts || []).length, cls: 'num' },
      { t: 'Metadata', v: o => Object.entries(o.metadata || {}).map(([k, v]) => `${k}=${v}`).join(', ') },
    ],
  },
  computemigs: {
    title: 'Migrations', one: 'migration', svc: 'compute', noun: 'server migration', path: '/os-migrations', key: 'migrations',
    idKey: 'uuid', name: o => `${pretty(o.migration_type || 'migration')} of ${nameOf('servers', o.instance_uuid)}`, fixed: true, listOnly: true, latest: 100,
    cols: [
      { t: 'Server', v: o => nameCell(nameOf('servers', o.instance_uuid), o.uuid), s: o => nameOf('servers', o.instance_uuid) },
      { t: 'Type', v: o => pretty(o.migration_type || ''), s: o => o.migration_type },
      { t: 'Status', v: o => status(o.status), s: o => o.status },
      { t: 'From', v: o => o.source_compute, s: o => o.source_compute },
      { t: 'To', v: o => o.dest_compute, s: o => o.dest_compute },
      { t: 'Created', v: o => ago(utc(o.created_at)), s: o => o.created_at },
    ],
    transient: migrating,
  },
  bmnodes: {
    title: 'Bare metal nodes', one: 'node', svc: 'baremetal', noun: 'baremetal node', path: '/nodes', list: '/nodes/detail', key: 'nodes', idKey: 'uuid',
    cols: [
      { t: 'Name', v: o => nameCell(o.name, o.uuid), s: o => o.name },
      { t: 'Power', v: o => status(o.power_state, o.target_power_state), s: o => o.power_state },
      { t: 'Provisioning', v: o => status(o.provision_state), s: o => o.provision_state },
      { t: 'Maintenance', v: o => yes(o.maintenance), s: o => o.maintenance },
      { t: 'Resource class', v: o => o.resource_class, s: o => o.resource_class },
      { t: 'Server', v: o => nameOf('servers', o.instance_uuid), s: o => nameOf('servers', o.instance_uuid) },
    ],
    transient: nodeBusy,
  },
  bmports: {
    title: 'Bare metal ports', one: 'port', svc: 'baremetal', noun: 'baremetal port', path: '/ports', list: '/ports/detail', key: 'ports', idKey: 'uuid', nameKey: 'address',
    names: ['bmnodes'],
    cols: [
      { t: 'Address', v: o => nameCell(o.address, o.uuid), s: o => o.address },
      { t: 'Node', v: o => nameOf('bmnodes', o.node_uuid), s: o => nameOf('bmnodes', o.node_uuid) },
      { t: 'PXE', v: o => yes(o.pxe_enabled), s: o => o.pxe_enabled },
      { t: 'Physical network', v: o => o.physical_network, s: o => o.physical_network },
    ],
  },
  projects: {
    title: 'Projects', one: 'project', svc: 'identity', noun: 'project', path: '/projects', key: 'projects', item: 'project',
    fallback: '/auth/projects',
    cols: [
      { t: 'Name', v: o => nameCell(o.name, o.id), s: o => o.name },
      { t: 'Enabled', v: o => yes(o.enabled), s: o => o.enabled },
      { t: 'Description', v: o => o.description, s: o => o.description },
    ],
  },
  users: {
    title: 'Users', one: 'user', svc: 'identity', noun: 'user', path: '/users', key: 'users', item: 'user',
    cols: [
      { t: 'Name', v: o => nameCell(o.name, o.id), s: o => o.name },
      { t: 'Enabled', v: o => yes(o.enabled), s: o => o.enabled },
      { t: 'Email', v: o => o.email, s: o => o.email },
    ],
  },
};

for (const [key, r] of Object.entries(R)) {
  r.key_ = key;
  r.id ||= o => o[r.idKey || 'id'];
  r.name ||= o => o[r.nameKey || 'name'];
  r.itemPath = id => `${r.path}/${encodeURIComponent(id)}`;
  define(key, {
    transient: r.transient,
    fetch: r.fetch || (async () => {
      let items;
      try {
        const query = { ...r.query, ...(scope.all && r.all), ...(r.latest && { limit: r.latest }) };
        items = await listAll(r.svc, r.list || r.path, r.key, query, r.latest && 1);
      } catch (e) {
        if (!(r.fallback && e.status === 403)) throw e;
        items = await listAll(r.svc, r.fallback, r.key);
      }
      if (r.unwrap) items = items.map(r.unwrap);
      return r.sort ? items.sort(r.sort) : items;
    }),
  });
}

export function setAll(on) {
  scope.all = on;
  sessionStorage.setItem('all-projects', on ? '1' : '');
  return refresh(...Object.keys(R).filter(k => R[k].all && me.services.includes(R[k].svc)));
}

export async function getOne(r, id) {
  if (r.listOnly) return (await load(r.key_)).find(o => r.id(o) === id);
  const d = await os.get(r.svc, r.itemPath(id));
  return r.item ? d[r.item] : d;
}

define('azs', {
  fetch: async () => ((await os.get('compute', '/os-availability-zone')).availabilityZoneInfo || [])
    .filter(z => z.zoneState?.available).map(z => z.zoneName),
});

const absolute = async svc => (await os.get(svc, '/limits'))?.limits?.absolute || {};
define('limits.compute', { fetch: () => absolute('compute') });
define('limits.volume', { fetch: () => absolute('volume') });
define('limits.share', { fetch: () => absolute('shared-file-system') });
define('quota.network', { fetch: async () => (await os.get('network', `/quotas/${me.projectId}/details.json`)).quota || {} });

// Names when unique, IDs otherwise: command lines stay readable.
export function options(key, only) {
  const r = R[key];
  const all = peek(key) || [];
  const count = {};
  for (const o of all) count[r.name(o)] = (count[r.name(o)] || 0) + 1;
  const items = only ? all.filter(only) : all;
  return items.map(o => {
    const n = r.name(o), id = r.id(o);
    return { value: n && count[n] === 1 ? n : id, label: n || short(id), sub: id !== n ? id : '', meta: o.status ? pretty(o.status) : '' };
  });
}

export function keysForCommand(name) {
  const hit = [];
  for (const [k, r] of Object.entries(R)) if (name === r.noun || name.startsWith(r.noun + ' ')) hit.push(k);
  if (name.startsWith('server ')) hit.push('volumes', 'fips', 'ports');
  if (name.startsWith('router ')) hit.push('ports');
  if (name.startsWith('floating ip')) hit.push('servers');
  if (/^(volume|server) /.test(name)) hit.push('limits.volume', 'limits.compute');
  if (name.startsWith('share ')) hit.push('ssnaps', 'limits.share');
  if (name.startsWith('subnet ')) hit.push('networks');
  return [...new Set(hit)];
}
