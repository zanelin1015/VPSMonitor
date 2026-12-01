import type { AgentEntryConfig, AgentEntryMapping, EntryConnectionConfig, EntryEndpoint, XUINodeView } from '../types'

export interface EntryTarget {
  type: 'xui' | 'realm' | 'haproxy'
  id: string
  name: string
  port: number
  transport: 'tcp' | 'udp' | 'both'
  protocol?: string
}

export function xuiEntryTransport(node: XUINodeView): EntryTarget['transport'] {
  if (['hysteria', 'hysteria2', 'tuic', 'wireguard'].includes((node.protocol || '').toLowerCase()) || ['kcp', 'mkcp', 'quic', 'udp'].includes((node.network || '').toLowerCase())) return 'udp'
  return node.protocol?.toLowerCase() === 'shadowsocks' ? 'both' : 'tcp'
}

export function entryTargets(entry: AgentEntryConfig, nodes: XUINodeView[]): EntryTarget[] {
  return [
    ...nodes.filter((node) => !node.realm_target_agent_id && !['realm', 'haproxy'].includes(node.route?.match_scope)).map((node) => ({
      type: 'xui' as const, id: String(node.id), name: node.remark || node.tag || `入站 #${node.id}`, port: node.port || 0, transport: xuiEntryTransport(node), protocol: node.protocol,
    })),
    ...(entry.port_forwarding?.rules || []).map((rule) => ({
      type: 'realm' as const, id: rule.id || `realm-${rule.listen_port}`, name: rule.name || `Realm :${rule.listen_port}`, port: rule.listen_port || 0, transport: (rule.network === 'udp' ? 'udp' : ['both', 'tcp+udp'].includes(rule.network || '') ? 'both' : 'tcp') as EntryTarget['transport'],
    })),
    ...(entry.haproxy?.rules || []).map((rule) => ({
      type: 'haproxy' as const, id: rule.id || `haproxy-${rule.listen_port}`, name: rule.name || `HAProxy :${rule.listen_port}`, port: rule.listen_port || 0, transport: 'tcp' as const,
    })),
  ]
}

export function entryUsesDockerMapping(entry: AgentEntryConfig, type?: string): boolean {
  return type === 'xui' && entry.connection?.deployment === 'docker' && entry.connection?.docker_network === 'bridge'
}

export function entryUsesPortMapping(entry: AgentEntryConfig): boolean {
  return entry.connection?.public_access === 'nat' || entry.connection?.public_access === 'cnix'
}

export type EntryScope = NonNullable<AgentEntryMapping['scope']>

export function entryMappingScope(mapping: AgentEntryMapping): EntryScope {
  return mapping.scope || 'public'
}

export function publicMappingIsActive(entry: AgentEntryConfig, mapping: AgentEntryMapping): boolean {
  return entryMappingScope(mapping) === 'public' && (entryUsesPortMapping(entry) || !mapping.scope)
}

export function normalizeEntryAccess(connection: EntryConnectionConfig = {}) {
  const { public_access, ...rest } = connection
  return public_access === 'cnix' ? { ...rest, public_access: 'nat' as const, ix_enabled: true } : { ...rest, public_access }
}

export function entryAccessLabel(connection: EntryConnectionConfig): string {
  const { public_access = 'direct', ix_enabled } = normalizeEntryAccess(connection)
  if (public_access === 'none') return ix_enabled ? '仅 IX' : '无对外入口'
  const publicLabel = public_access === 'nat' ? '公网 NAT' : '公网直连'
  return ix_enabled ? publicLabel + ' + IX' : publicLabel
}

export function clientEntryVisibility(entry?: AgentEntryConfig, tags: string[] = []) {
  const connection = normalizeEntryAccess(entry?.connection)
  const tagNames = tags.map((tag) => tag.trim().toLowerCase())
  const ixRelay = entry?.classification?.purposes?.includes('ix_relay') || tagNames.includes('ix') || tagNames.includes('ix 中转')
  return {
    showConnection: Boolean(ixRelay || connection.ix_enabled || connection.public_access === 'nat' || tagNames.includes('nat')),
    isIXClient: Boolean(ixRelay || (connection.ix_enabled && connection.public_access === 'none')),
  }
}

export function validEntryHost(host: string): boolean {
  const value = host.trim()
  if (value.includes(':')) {
    try { const parsed = new URL(`http://[${value.replace(/^\[|\]$/g, '')}]/`); return parsed.hostname !== '[::]' && parsed.hostname !== '[::1]' } catch { return false }
  }
  if (!value || value.length > 253 || /[:/@?#*\[\]\s\\]/.test(value) || value.toLowerCase() === 'localhost' || /^127\./.test(value) || value === '0.0.0.0') return false
  if (/^[\d.]+$/.test(value)) return value.split('.').length === 4 && value.split('.').every((part) => Number(part) <= 255 && part !== '')
  return value.replace(/\.$/, '').split('.').every((part) => part.length <= 63 && /^[a-z\d](?:[a-z\d-]*[a-z\d])?$/i.test(part))
}

const validPort = (port?: number) => Number.isInteger(port) && Number(port) > 0 && Number(port) <= 65535
const firstValue = (...values: (string | undefined)[]) => values.map((value) => value?.trim()).find(Boolean) || ''
const sameTarget = (a: AgentEntryMapping, b: AgentEntryMapping) => a.target_type === b.target_type && a.target_id === b.target_id
const publicMappingHost = (entry: AgentEntryConfig, mapping: AgentEntryMapping) => firstValue(mapping.address, entry.connection?.public_address, entry.import_domain)

function mappingHostPort(entry: AgentEntryConfig, mapping: AgentEntryMapping) {
  const docker = entryMappingScope(mapping) === 'public' && entryUsesDockerMapping(entry, mapping.target_type)
    ? entry.mappings?.find((row) => row.use_for_export && row.scope === 'docker' && sameTarget(row, mapping))
    : undefined
  return docker ? docker.host_port : mapping.host_port
}

function publicMappingPort(entry: AgentEntryConfig, mapping: AgentEntryMapping) {
  if (entryUsesPortMapping(entry)) return mapping.external_port
  return entryUsesDockerMapping(entry, mapping.target_type) ? mappingHostPort(entry, mapping) : mapping.internal_port
}

function validateEntryScope(entry: AgentEntryConfig, scope: EntryScope): string {
  const connection = normalizeEntryAccess(entry.connection)
  if (scope === 'public') {
    if (connection.public_access === 'none') return ''
    if (connection.public_address && !validEntryHost(connection.public_address)) return '公网入口请填写有效域名或 IP，不包含端口或 URL 路径'
  }
  if (scope === 'ix') {
    if (!connection.ix_enabled) return ''
    if (connection.ix_internal_address && !validEntryHost(connection.ix_internal_address)) return 'IX 内网入口请填写有效域名或 IP，不包含端口或 URL 路径'
  }
  if (scope === 'docker' && !entryUsesDockerMapping(entry, 'xui')) return ''
  const defaults = new Set<string>()
  const active: AgentEntryMapping[] = []
  for (const [index, mapping] of (entry.mappings || []).entries()) {
    if (!mapping.use_for_export || entryMappingScope(mapping) !== scope) continue
    if (scope === 'public' && !publicMappingIsActive(entry, mapping)) continue
    const prefix = `第 ${index + 1} 条连接映射：`
    if (!mapping.target_id || !['xui', 'realm', 'haproxy'].includes(mapping.target_type || '') || (scope === 'docker' && mapping.target_type !== 'xui')) return prefix + '请选择节点'
    if (mapping.target_type === 'xui' && (!/^\d+$/.test(mapping.target_id) || Number(mapping.target_id) <= 0)) return prefix + '入站 ID 无效'
    if (!validPort(mapping.internal_port)) return prefix + '内部端口必须为 1–65535'
    if (!['tcp', 'udp', 'both'].includes(mapping.transport || '')) return prefix + '请选择 TCP、UDP 或 TCP+UDP'
    const hostPort = mappingHostPort(entry, mapping)
    if ((scope === 'docker' || (scope === 'public' && entryUsesDockerMapping(entry, mapping.target_type))) && !validPort(hostPort)) return prefix + '请填写服务器端口（1–65535）'
    if (scope === 'ix' && !validPort(mapping.external_port)) return prefix + '请填写 IX 入口端口（1–65535）'
    if (scope === 'public') {
      if (entryUsesPortMapping(entry) && !validPort(mapping.external_port)) return prefix + '请填写公网端口（1–65535）'
      if (!validEntryHost(publicMappingHost(entry, mapping))) return prefix + '请填写公网入口域名或 IP'
    }
    const key = `${mapping.target_type}:${mapping.target_id}`
    if (mapping.default_export && defaults.has(key)) return prefix + '同一节点只能有一个默认导出入口'
    if (mapping.default_export) defaults.add(key)
    for (const other of active) {
      if (sameTarget(other, mapping)) {
        if (scope !== 'public') return prefix + '同一节点只能登记一条此类映射'
        continue
      }
      if (other.transport !== mapping.transport && other.transport !== 'both' && mapping.transport !== 'both') continue
      if (scope !== 'ix' && entryUsesDockerMapping(entry, other.target_type) && entryUsesDockerMapping(entry, mapping.target_type) && mappingHostPort(entry, other) === hostPort) return prefix + '服务器端口与其他 Docker 节点冲突'
      if (scope === 'ix' && other.external_port === mapping.external_port) return prefix + 'IX 入口端口与其他节点冲突'
      if (scope === 'public' && publicMappingHost(entry, other).toLowerCase() === publicMappingHost(entry, mapping).toLowerCase() && publicMappingPort(entry, other) === publicMappingPort(entry, mapping)) return prefix + '公网地址、端口与其他节点冲突'
    }
    active.push(mapping)
  }
  return ''
}

export function validateEntryConnection(entry: AgentEntryConfig): string {
  return validateEntryScope(entry, 'docker') || validateEntryScope(entry, 'public') || validateEntryScope(entry, 'ix')
}

function preferredMapping(rows: AgentEntryMapping[]) {
  return rows.length === 1 ? rows[0] : rows.find((row) => row.default_export)
}

function mappingTargetError(mapping: AgentEntryMapping, target: EntryTarget) {
  if (mapping.internal_port !== target.port) return '节点监听端口已变化，请重新确认映射'
  if (mapping.transport !== 'both' && mapping.transport !== target.transport) return `映射未覆盖节点所需的 ${target.transport.toUpperCase()}`
  return ''
}

// Preview mirrors the server resolver. Links are generated by the server.
export function resolveEntryEndpoint(entry: AgentEntryConfig, target: EntryTarget, fallbackHost = '', scope: 'public' | 'ix' = 'public'): EntryEndpoint {
  const connection = normalizeEntryAccess(entry.connection)
  const bridge = entryUsesDockerMapping(entry, target.type)
  const nat = scope === 'public' && entryUsesPortMapping(entry)
  const base: EntryEndpoint = { internal_port: target.port, host_port: target.port, transport: target.transport }
  const fail = (error: string): EntryEndpoint => ({ ...base, error })
  if (!validPort(target.port)) return fail('节点监听端口无效')
  if (scope === 'public' && connection.public_access === 'none') return fail('未启用公网入口')
  if (scope === 'ix' && !connection.ix_enabled) return fail('未启用 IX 入口')
  const error = validateEntryScope(entry, 'docker') || validateEntryScope(entry, scope)
  if (error) return fail(error)

  const mappings = (mappingScope: EntryScope) => (entry.mappings || []).filter((row) => row.use_for_export && entryMappingScope(row) === mappingScope && row.target_type === target.type && row.target_id === target.id)
  const rows = scope === 'public' ? mappings(scope).filter((row) => publicMappingIsActive(entry, row)) : mappings(scope)
  const selected = preferredMapping(rows)
  if (!selected && rows.length) return fail('存在多个映射，请指定默认导出入口')
  if (nat && !selected) return fail('缺少节点端口映射，请在连接与入口中配置')
  const targetError = selected && mappingTargetError(selected, target)
  if (targetError) return fail(targetError)

  let address = selected ? publicMappingHost(entry, selected) : firstValue(connection.public_address, fallbackHost)
  if (scope === 'ix') {
    address = firstValue(connection.ix_internal_address)
    if (!address) return fail('请填写 IX 入口地址')
  }
  if (!address) return fail('缺少对外连接地址')
  if (scope === 'public' && connection.ix_enabled && connection.ix_internal_address &&
    normalizedEntryAddress(address) === normalizedEntryAddress(connection.ix_internal_address)) return fail('IX 地址不能用于公网导出')

  let hostPort = target.port
  if (bridge) {
    const docker = preferredMapping(mappings('docker')) || (scope === 'public' && selected) || preferredMapping(mappings('public'))
    if (!docker || !validPort(docker.host_port)) return fail('缺少节点的 Docker 宿主机端口')
    const dockerError = mappingTargetError(docker, target)
    if (dockerError) return fail(dockerError)
    hostPort = Number(docker.host_port)
  }
  const external = Boolean(selected && (nat || scope === 'ix'))
  return { ...base, address: address.replace(/^\[|\]$/g, ''), host_port: hostPort, port: external ? selected?.external_port : hostPort, mapped: bridge || external }
}

function normalizedEntryAddress(value: string) {
  const host = value.trim().replace(/\.$/, '').replace(/^\[|\]$/g, '').toLowerCase()
  if (!host.includes(':')) return host
  try {
    return new URL(`http://[${host}]`).hostname
  } catch {
    return host
  }
}

export function formatEntryEndpoint(endpoint?: EntryEndpoint): string {
  if (!endpoint?.address || !endpoint.port || endpoint.error) return ''
  return `${endpoint.address.includes(':') ? `[${endpoint.address.replace(/^\[|\]$/g, '')}]` : endpoint.address}:${endpoint.port}`
}
