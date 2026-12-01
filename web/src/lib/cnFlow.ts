import type { ClientChainStep, ClientChainView, DashboardAgentView, IPGeoView, TopologyLinkView } from '../types'
import { normalizeNodeAnchorLabel } from './appHelpers'

export interface CNFlowHop {
  currentAgentID?: string
  currentAgentName?: string
  currentInboundLabel?: string
  currentDetail?: string
  outboundLabel: string
  outboundDetail: string
  outboundTargetIP?: string
  outboundTargetGeo?: IPGeoView
  routeScope?: string
  ruleIndex?: number
  targetAgentID?: string
  targetAgentName?: string
  targetInboundLabel?: string
  targetDetail?: string
  targetProtocol?: string
  targetClientLabel?: string
}

interface CNFlowRelay {
  key: string
  agentID: string
  agentName?: string
  label?: string
  detail?: string
}

export interface CNFlowRow {
  key: string
  rootAgentID: string
  rootAgentName?: string
  rootAgentTags?: string[]
  clientLabel: string
  clientDetail?: string
  entryLabel: string
  entryRelay?: CNFlowRelay
  hops: CNFlowHop[]
  exitCountryCode: string
  exitCountryLabel: string
  exitReason: string
  loopDetected?: boolean
  unresolvedReason?: string
  searchText: string
}

export function shouldShowChainWarning(row: CNFlowRow): boolean {
  if (!row.unresolvedReason) {
    return false
  }
  const lastHop = row.hops[row.hops.length - 1]
  return !isExpectedTerminalExit(lastHop?.outboundLabel, lastHop?.outboundDetail, row.unresolvedReason)
}

export function buildCNFlowRows(chains: ClientChainView[], agents: DashboardAgentView[], links: TopologyLinkView[]): CNFlowRow[] {
  const agentByID = new Map(agents.map((agent) => [agent.agent_id, agent]))
  const rows = chains.map((chain) => {
    const clientStep = chain.steps.find((step) => step.step_type === 'client')
    const entryStep = chain.steps.find((step) => step.step_type === 'inbound')
    const entryLabel = entryStep ? `${entryStep.label}${entryStep.port ? `:${entryStep.port}` : ''}` : chain.root_inbound_tag || '-'
    const entryRelay = findEntryForwardingRelay(chain, entryStep, entryLabel, links)
    const hops: CNFlowHop[] = []
    for (let index = 0; index < chain.steps.length; index += 1) {
      const step = chain.steps[index]
      if (step.step_type !== 'outbound') {
        continue
      }
      const nextMatch = chain.steps.slice(index + 1).find((item) => item.step_type === 'match')
      const currentInbound = [...chain.steps.slice(0, index)].reverse().find((item) => item.step_type === 'inbound' || item.step_type === 'match')
      hops.push({
        currentAgentID: currentInbound?.agent_id || step.agent_id || chain.root_agent_id,
        currentAgentName: currentInbound?.agent_name || step.agent_name || chain.root_agent_name,
        currentInboundLabel: currentInbound ? `${currentInbound.label}${currentInbound.port ? `:${currentInbound.port}` : ''}` : entryStep?.label || chain.root_inbound_tag,
        currentDetail: currentInbound?.detail,
        outboundLabel: step.label,
        outboundDetail: step.detail || step.target || '-',
        outboundTargetIP: step.target_ip,
        outboundTargetGeo: step.target_geo,
        routeScope: step.route_scope,
        ruleIndex: step.rule_index,
        targetAgentID: nextMatch?.agent_id,
        targetAgentName: nextMatch?.agent_name,
        targetInboundLabel: nextMatch ? formatStepNodeLabel(nextMatch) : undefined,
        targetDetail: nextMatch?.detail,
        targetProtocol: nextMatch?.protocol,
      })
    }
    const lastHop = hops[hops.length - 1]
    const lastOutbound = [...chain.steps].reverse().find((step) => step.step_type === 'outbound')
    const exitAgentID = lastHop?.targetAgentID || lastOutbound?.agent_id || chain.root_agent_id
    const exitAgent = exitAgentID ? agentByID.get(exitAgentID) : undefined
    const country = inferExitCountry(exitAgent, lastOutbound)
    const searchText = buildChainSearchText(chain, hops, country, entryRelay)
    return {
      key: chain.key,
      rootAgentID: chain.root_agent_id,
      rootAgentName: chain.root_agent_name,
      rootAgentTags: chain.root_agent_tags,
      clientLabel: clientStep?.label || chain.root_client_email || 'anonymous-client',
      clientDetail: clientStep?.detail || chain.root_client_remark,
      entryLabel,
      entryRelay,
      hops,
      exitCountryCode: country.code,
      exitCountryLabel: country.label,
      exitReason: buildExitReason(exitAgent, lastOutbound, chain.unresolved_reason),
      loopDetected: chain.loop_detected,
      unresolvedReason: isExpectedTerminalExit(lastOutbound?.label, lastOutbound?.target || lastOutbound?.detail, chain.unresolved_reason)
        ? undefined
        : chain.unresolved_reason,
      searchText,
    }
  })
  const clientsByEntry = new Map<string, string[]>()
  for (const row of rows) {
    const key = flowEntryKey(row.rootAgentID, row.entryLabel)
    clientsByEntry.set(key, [...(clientsByEntry.get(key) || []), row.clientLabel])
  }
  for (const row of rows) {
    for (const hop of row.hops) {
      if (!hop.targetAgentID || !hop.targetInboundLabel) {
        continue
      }
      const labels = clientsByEntry.get(flowEntryKey(hop.targetAgentID, hop.targetInboundLabel)) || []
      if (labels.length === 1) {
        hop.targetClientLabel = labels[0]
      } else if (labels.length > 1) {
        hop.targetClientLabel = `${labels.length} 个节点客户端`
      }
    }
  }
  return rows
}

export function filterCNFlowRows(rows: CNFlowRow[], query: string): CNFlowRow[] {
  const tokens = query
    .trim()
    .toLowerCase()
    .split(/\s+/)
    .filter(Boolean)
  if (!tokens.length) {
    return rows
  }
  return rows.filter((row) => tokens.every((token) => row.searchText.includes(token)))
}

function findEntryForwardingRelay(
  chain: ClientChainView,
  entryStep: ClientChainStep | undefined,
  entryLabel: string,
  links: TopologyLinkView[],
): CNFlowRelay | undefined {
  const targetPort = entryStep?.port || 0
  const normalizedEntryLabel = normalizeNodeAnchorLabel(entryLabel).toLowerCase()
  const candidates = links.filter((link) => {
    const target = link.final_target || link.target
    const protocol = (link.source.protocol || '').toLowerCase()
    if (!['realm', 'haproxy'].includes(protocol) || link.source.agent_id === chain.root_agent_id) {
      return false
    }
    if (target.agent_id !== chain.root_agent_id) {
      return false
    }
    if (targetPort && target.port && targetPort === target.port) {
      return true
    }
    const targetLabel = normalizeNodeAnchorLabel(`${target.inbound_name || target.inbound_tag || ''}${target.port ? `:${target.port}` : ''}`).toLowerCase()
    return targetLabel !== '' && targetLabel === normalizedEntryLabel
  })
  const relayLink = candidates.find((candidate) => !candidates.some((other) => (
    other.key !== candidate.key && other.target.agent_id === candidate.source.agent_id
  ))) || candidates.sort((a, b) => (b.realm_hops?.length || 0) - (a.realm_hops?.length || 0))[0]
  if (!relayLink) {
    return undefined
  }
  return {
    key: relayLink.key,
    agentID: relayLink.source.agent_id,
    agentName: relayLink.source.agent_name,
    label: relayLink.source.outbound_tag || 'realm',
    detail: relayLink.source.target,
  }
}

export function uniqueEntryRelays(rows: CNFlowRow[]): CNFlowRelay[] {
  const relays = new Map<string, CNFlowRelay>()
  rows.forEach((row) => {
    if (!row.entryRelay) {
      return
    }
    if (!relays.has(row.entryRelay.key)) {
      relays.set(row.entryRelay.key, row.entryRelay)
    }
  })
  return Array.from(relays.values())
}

function buildChainSearchText(chain: ClientChainView, hops: CNFlowHop[], country: { code: string; label: string }, entryRelay?: CNFlowRelay): string {
  const values: Array<string | undefined> = [
    chain.key,
    chain.root_agent_id,
    chain.root_agent_name,
    ...(chain.root_agent_tags || []),
    chain.root_client_email,
    chain.root_client_remark,
    chain.root_inbound_tag,
    chain.unresolved_reason,
    entryRelay?.agentID,
    entryRelay?.agentName,
    entryRelay?.label,
    entryRelay?.detail,
    country.code,
    country.label,
  ]
  chain.steps.forEach((step) => {
    values.push(
      step.step_type,
      step.agent_id,
      step.agent_name,
      ...(step.agent_tags || []),
      step.label,
      step.detail,
      step.protocol,
      step.outbound_tag,
      step.target,
      step.target_ip,
      step.target_geo?.ip,
      step.target_geo?.country_code,
      step.target_geo?.country_name,
      step.target_geo?.region_name,
      step.target_geo?.city,
      step.match_reason,
    )
    if (step.port) {
      values.push(String(step.port))
    }
    if (step.rule_index) {
      values.push(String(step.rule_index))
    }
  })
  hops.forEach((hop) => {
    values.push(
      hop.currentAgentID,
      hop.currentAgentName,
      hop.currentInboundLabel,
      hop.currentDetail,
      hop.outboundLabel,
      hop.outboundDetail,
      hop.outboundTargetIP,
      hop.outboundTargetGeo?.ip,
      hop.outboundTargetGeo?.country_code,
      hop.outboundTargetGeo?.country_name,
      hop.outboundTargetGeo?.region_name,
      hop.outboundTargetGeo?.city,
      hop.targetAgentID,
      hop.targetAgentName,
      hop.targetInboundLabel,
      hop.targetDetail,
      hop.targetProtocol,
      hop.targetClientLabel,
    )
  })
  return values.filter(Boolean).join(' ').toLowerCase()
}

function formatStepNodeLabel(step: ClientChainStep): string {
  return `${step.label}${step.port ? `:${step.port}` : ''}`
}

function flowEntryKey(agentID: string, label: string): string {
  return `${agentID}:${normalizeNodeAnchorLabel(label).toLowerCase()}`
}

function isExpectedTerminalExit(label?: string, target?: string, unresolvedReason?: string): boolean {
  if (!unresolvedReason?.includes('did not match')) {
    return false
  }
  const terminalText = `${label || ''} ${target || ''}`.toLowerCase()
  return ['direct', 'freedom', 'blocked', 'blackhole'].some((token) => terminalText.includes(token))
}

function inferExitCountry(agent?: DashboardAgentView, outbound?: ClientChainStep): { code: string; label: string } {
  if (outbound?.label === 'blocked') {
    return { code: 'BLOCK', label: 'Blocked' }
  }
  if (outbound?.target_geo?.country_code || outbound?.target_geo?.country_name) {
    return {
      code: outbound.target_geo.country_code || 'GEO',
      label: outbound.target_geo.country_name || outbound.target_geo.country_code || 'GeoIP',
    }
  }
  const haystack = [agent?.agent_name, agent?.agent_id, ...(agent?.tags || []), outbound?.target, outbound?.detail, outbound?.label]
    .filter(Boolean)
    .join(' ')
    .toLowerCase()
  const countryMap: Array<[string, string[], string]> = [
    ['CN', [' cn', 'china', 'mainland', '中国'], 'China'],
    ['HK', ['hk', 'hong kong', '香港'], 'Hong Kong'],
    ['SG', ['sg', 'singapore', '新加坡'], 'Singapore'],
    ['US', ['us', 'usa', 'united states', 'america', 'cox', '美国'], 'United States'],
    ['JP', ['jp', 'japan', '日本'], 'Japan'],
    ['KR', ['kr', 'korea', '韩国'], 'Korea'],
    ['DE', ['de', 'germany', '德国'], 'Germany'],
    ['GB', ['uk', 'gb', 'britain', '英国'], 'United Kingdom'],
  ]
  for (const [code, tokens, label] of countryMap) {
    if (tokens.some((token) => haystack.includes(token.trim()))) {
      return { code, label }
    }
  }
  return { code: 'UNK', label: agent?.agent_name || outbound?.target || 'Unknown Exit' }
}

function buildExitReason(agent?: DashboardAgentView, outbound?: ClientChainStep, unresolvedReason?: string): string {
  if (outbound?.label === 'blocked') {
    return '流量被 blackhole 阻断'
  }
  if (outbound?.label === 'direct') {
    return `${agent?.agent_name || outbound.agent_name || '当前 VPS'} direct 出站`
  }
  if (outbound?.target_geo?.country_name) {
    const location = [outbound.target_geo.country_name, outbound.target_geo.region_name, outbound.target_geo.city].filter(Boolean).join(' / ')
    return `${outbound.target || outbound.detail || outbound.label} · ${outbound.target_geo.ip || outbound.target_ip || 'resolved IP'} · ${location}`
  }
  if (unresolvedReason?.includes('did not match')) {
    return outbound?.target ? `未匹配到下一跳，按 ${outbound.target} 作为出口` : '未匹配到下一跳，按当前 VPS 出口'
  }
  return outbound?.target || agent?.summary.observed_ip || agent?.summary.public_ipv4 || '出口由最后一跳决定'
}

export function uniqueCountries(rows: CNFlowRow[]): string[] {
  return Array.from(new Set(rows.map((row) => row.exitCountryCode)))
}

export function translateChainReason(reason: string): string {
  if (reason.includes('did not match')) {
    return '最后出站未匹配到下游入站'
  }
  if (reason.includes('loop')) {
    return '检测到循环链路'
  }
  if (reason.includes('missing')) {
    return '配置引用缺失'
  }
  return reason
}
