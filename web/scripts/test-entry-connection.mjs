import assert from 'node:assert/strict'
import { build } from 'esbuild'
import { mkdtemp, rm } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'

const dir = await mkdtemp(join(tmpdir(), 'entry-connection-'))
try {
  const load = async (name, path) => {
    const outfile = join(dir, `${name}.mjs`)
    await build({ entryPoints: [fileURLToPath(new URL(path, import.meta.url))], outfile, bundle: true, platform: 'node', format: 'esm' })
    return import(pathToFileURL(outfile).href)
  }
  const lib = await load('entry', '../src/lib/entryConnection.ts')
  const config = await load('config', '../src/lib/appHelpersConfig.ts')
  const helpers = await load('helpers', '../src/lib/managedConfigHelpers.ts')
  const outbound = await load('outbound', '../src/components/xuiActionFormShared.ts')
  const target = { type: 'xui', id: '7', port: 20001, transport: 'tcp' }
  const entry = { connection: { deployment: 'docker', docker_network: 'bridge', public_access: 'nat', public_address: 'nat.example.com' }, mappings: [{ use_for_export: true, target_type: 'xui', target_id: '7', internal_port: 20001, host_port: 30001, external_port: 333, transport: 'tcp', default_export: true }] }
  for (const [deployment, docker_network, public_access, port] of [['native', '', 'direct', 20001], ['native', '', 'nat', 333], ['native', '', 'cnix', 333], ['docker', 'host', 'direct', 20001], ['docker', 'host', 'nat', 333], ['docker', 'host', 'cnix', 333], ['docker', 'bridge', 'direct', 30001], ['docker', 'bridge', 'nat', 333], ['docker', 'bridge', 'cnix', 333]]) {
    const result = lib.resolveEntryEndpoint({ ...entry, connection: { ...entry.connection, deployment, docker_network, public_access } }, target, 'wrong.example.com')
    assert.equal(result.error, undefined)
    assert.equal(result.port, port)
    assert.equal(result.address, 'nat.example.com')
  }
  assert.equal(lib.validateEntryConnection({ ...entry, connection: { ...entry.connection, public_access: 'cnix', ix_internal_address: '10.0.0.12' } }), '')
  assert.match(lib.validateEntryConnection({ ...entry, connection: { ...entry.connection, public_access: 'cnix', ix_internal_address: 'https://10.0.0.12/path' } }), /IX 内网入口/)
  for (const [public_access, ix_enabled, label] of [
    ['none', false, '无对外入口'],
    ['direct', false, '公网直连'],
    ['nat', false, '公网 NAT'],
    ['none', true, '仅 IX'],
    ['direct', true, '公网直连 + IX'],
    ['nat', true, '公网 NAT + IX'],
  ]) {
    assert.equal(lib.entryAccessLabel({ public_access, ix_enabled }), label)
  }
  const ixTarget = { type: 'realm', id: 'hk-ss', port: 12255, transport: 'both' }
  const ixEntry = { connection: { public_access: 'none', ix_enabled: true, ix_internal_address: '10.0.0.12' } }
  assert.equal(lib.formatEntryEndpoint(lib.resolveEntryEndpoint(ixEntry, ixTarget, '', 'ix')), '10.0.0.12:12255')
  assert.match(lib.resolveEntryEndpoint(ixEntry, ixTarget, 'retained.example.com').error, /未启用公网入口/)
  const mixedEntry = { ...ixEntry, connection: { ...ixEntry.connection, public_access: 'nat', public_address: 'nat.example.com' }, mappings: [
    { scope: 'public', use_for_export: true, target_type: 'realm', target_id: 'hk-ss', internal_port: 12255, external_port: 31225, transport: 'both' },
    { scope: 'ix', use_for_export: true, target_type: 'realm', target_id: 'hk-ss', internal_port: 12255, external_port: 21225, transport: 'both' },
  ] }
  assert.equal(lib.formatEntryEndpoint(lib.resolveEntryEndpoint(mixedEntry, ixTarget)), 'nat.example.com:31225')
  assert.equal(lib.formatEntryEndpoint(lib.resolveEntryEndpoint(mixedEntry, ixTarget, '', 'ix')), '10.0.0.12:21225')
  const ixAsPublic = { connection: { ...ixEntry.connection, public_access: 'direct' } }
  assert.match(lib.resolveEntryEndpoint(ixAsPublic, ixTarget, '10.0.0.12').error, /IX 地址不能用于公网导出/)
  assert.equal(lib.formatEntryEndpoint(lib.resolveEntryEndpoint(ixAsPublic, ixTarget, '', 'ix')), '10.0.0.12:12255')
  const directEntry = { ...mixedEntry, connection: { ...mixedEntry.connection, public_access: 'direct', public_address: 'direct.example.com' } }
  directEntry.mappings = mixedEntry.mappings.map((mapping) => ({ ...mapping, address: 'old-nat.example.com' }))
  assert.equal(lib.formatEntryEndpoint(lib.resolveEntryEndpoint(directEntry, ixTarget)), 'direct.example.com:12255')
  const ixRelay = { agent_id: 'ix', entry: { ...mixedEntry, port_forwarding: { rules: [{ id: 'hk-ss', listen_port: 12255, name: 'HK-SS', network: 'both' }] } } }
  assert.equal(helpers.realmForwardTargetPortOptions(ixRelay, undefined, '10.0.0.12')[0].port, 21225)
  assert.deepEqual(config.normalizeEntryConfig({ connection: { public_access: 'cnix', ix_internal_address: ' 10.0.0.12 ' } }).connection,
    { public_access: 'nat', public_address: '', ix_enabled: true, ix_internal_address: '10.0.0.12' })
  assert.deepEqual(lib.clientEntryVisibility(), { showConnection: false, isIXClient: false })
  assert.deepEqual(lib.clientEntryVisibility({ connection: { public_access: 'direct' } }), { showConnection: false, isIXClient: false })
  assert.deepEqual(lib.clientEntryVisibility({ connection: { public_access: 'nat' } }), { showConnection: true, isIXClient: false })
  assert.deepEqual(lib.clientEntryVisibility(undefined, [' NAT ']), { showConnection: true, isIXClient: false })
  assert.deepEqual(lib.clientEntryVisibility({ classification: { purposes: ['ix_relay'] } }), { showConnection: true, isIXClient: true })
  assert.deepEqual(lib.clientEntryVisibility(undefined, ['IX']), { showConnection: true, isIXClient: true })
  assert.deepEqual(lib.clientEntryVisibility(ixEntry), { showConnection: true, isIXClient: true })
  assert.deepEqual(lib.clientEntryVisibility(directEntry), { showConnection: true, isIXClient: false })
  const realmTarget = { agent_id: 'relay', entry: { port_forwarding: { rules: [{ enabled: true, name: 'B -> C', listen_port: 20002 }] } }, summary: {} }
  const realmOptions = helpers.realmForwardTargetPortOptions(realmTarget, { nodes: [{ id: 7, remark: 'C 节点', port: 15601, enabled: true }], clients: [], outbounds: [], routing_rules: [], certificates: [], agent_id: 'relay', reported_at: '', collected_at: '', summary: {}, node_count: 1, client_count: 0, online_client_count: 0 })
  assert.equal(realmOptions[0].port, 20002, 'relay target should prefer its Realm listener')
  assert.equal(realmOptions[0].label, '20002 : B -> C', 'Realm target label should use port-first format')
  const nodeOptions = helpers.realmForwardTargetPortOptions({ agent_id: 'xui', entry: { port_forwarding: { rules: [] } }, summary: {} }, { nodes: [{ id: 7, remark: 'C 节点', port: 15601, enabled: true }], clients: [], outbounds: [], routing_rules: [], certificates: [], agent_id: 'xui', reported_at: '', collected_at: '', summary: {}, node_count: 1, client_count: 0, online_client_count: 0 })
  assert.equal(nodeOptions[0].port, 15601, 'x-ui target should prefer its node port')
  assert.equal(nodeOptions[0].label, '15601 : C 节点', 'node target label should use port-first format')
  assert.match(lib.resolveEntryEndpoint({ ...entry, mappings: [] }, target).error, /缺少/)
  assert.match(lib.resolveEntryEndpoint(entry, { ...target, port: 20002 }).error, /已变化/)
  assert.match(lib.resolveEntryEndpoint(entry, { ...target, transport: 'udp' }).error, /未覆盖/)
  assert.equal(lib.resolveEntryEndpoint({ mappings: [{ address: 'legacy.example.com', external_port: 333, internal_port: 20001 }] }, target, 'old.example.com').port, 20001)
  const base = config.createEmptyManagedConfig('agent')
  base.entry = config.normalizeEntryConfig(entry)
  for (const section of ['client', 'xui', 'entry', 'renewal']) {
    const saved = config.buildSectionSavePayload(base, structuredClone(base), section, 'agent')
    const restored = config.mergeSavedSectionIntoDraft(base, saved, section)
    assert.deepEqual(restored.entry.connection, base.entry.connection)
    assert.deepEqual(restored.entry.mappings, base.entry.mappings, `${section} save preserves bindings and ports`)
  }
  const node = { id: 7, port: 20001, protocol: 'vless', export_endpoint: lib.resolveEntryEndpoint(entry, target), tls_server_name: 'tls.example.com' }
  const client = { inbound_id: 7, email: 'alice', import_url: 'vless://uuid@nat.example.com:333?security=reality&sni=tls.example.com', auth_uuid: 'uuid' }
  const patch = outbound.buildOutboundImportPatch({ agent_id: 'source', summary: {} }, node, client, {})
  assert.equal(patch.port, 333, 'new outbounds must not use internal port')
  assert.equal(patch.address, 'nat.example.com')
  assert.equal(patch.server_name, 'tls.example.com')
  assert.throws(() => outbound.buildOutboundImportPatch({ summary: {} }, { ...node, export_endpoint: { error: '缺少映射' } }, client, {}), /缺少映射/)
  assert.equal(lib.formatEntryEndpoint({ address: '2001:db8::1', port: 333 }), '[2001:db8::1]:333')
  for (const host of ['nat.example.com', '1.161.63.29', '2001:db8::1', '[2001:db8::1]']) assert.ok(lib.validEntryHost(host), host)
  for (const host of ['https://example.com', 'example.com:333', '999.1.2.3', '0.0.0.0', '::', '::1', '127.0.0.1']) assert.equal(lib.validEntryHost(host), false, host)
  console.log('NAT/Docker endpoint, config preservation and outbound import tests passed')
} finally { await rm(dir, { recursive: true, force: true }) }
