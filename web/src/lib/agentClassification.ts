import type { DashboardAgentView } from '../types'
import { agentCountryCode } from './appHelpersAgent'
import { clientEntryVisibility } from './entryConnection'

export const purposeGroups = [
  { label: '线路机', options: [
    { value: 'domestic_entry', label: '国内入口' },
    { value: 'ix_relay', label: 'IX 中转' },
    { value: 'optimized_relay', label: '优化中转' },
    { value: 'xray_line', label: 'Xray 线路机' },
  ] },
  { label: '落地机', options: [
    { value: 'residential_exit', label: '家宽落地' },
    { value: 'datacenter_exit', label: '机房落地' },
  ] },
]

export const purposeLabels = Object.fromEntries(purposeGroups.flatMap(group => group.options.map(option => [option.value, option.label])))
export const routeTypeLabels = { iepl: 'IEPL 专线', optimized: '优化线路', standard: '普通线路' }

export function showsAgentRouteTypes({ entry, tags = [] }: Pick<DashboardAgentView, 'entry' | 'tags'>) {
  const purposes = entry?.classification?.purposes || []
  return purposes.includes('xray_line') &&
    !purposes.some(purpose => ['domestic_entry', 'residential_exit', 'datacenter_exit'].includes(purpose)) &&
    !tags.some(tag => ['国内入口', '家宽', '家宽落地', '机房落地'].includes(tag.trim())) &&
    entry?.connection?.public_access !== 'none' &&
    !clientEntryVisibility(entry, tags).isIXClient
}

const displayRegions = new Intl.DisplayNames(['zh-CN'], { type: 'region' })

export function classificationCountry(agent: DashboardAgentView) {
  return agentCountryCode(agent).trim().toUpperCase()
}

export function classificationCountryCodes(agents: DashboardAgentView[]) {
  return [...new Set(agents.map(classificationCountry).filter(Boolean))].sort()
}

export function classificationCountryLabel(code: string) {
  return code === 'CN' ? '中国大陆' : displayRegions.of(code) || code
}

export function classificationCities(agents: DashboardAgentView[], countryCode: string) {
  const normalizedCountry = countryCode.trim().toUpperCase()
  return [...new Set(agents
    .filter(agent => (agent.geo?.country_code || classificationCountry(agent)).trim().toUpperCase() === normalizedCountry)
    .flatMap(agent => [agent.entry?.classification?.city, agent.geo?.city])
    .map(city => city?.trim())
    .filter((city): city is string => Boolean(city)))]
    .sort((left, right) => left.localeCompare(right))
}

export function agentAssignmentRoles(agent: DashboardAgentView) {
  return agent.assignment_roles ?? {
    line: agent.tags?.includes('线路机') ?? false,
    landing: agent.tags?.includes('落地机') ?? false,
  }
}

export function suggestAgentPurposes(agent: DashboardAgentView) {
  const tags = agent.tags || []
  const purposes: string[] = []
  const roles = agentAssignmentRoles(agent)
  if (roles.line && agent.node_count > 0) purposes.push('xray_line')
  if (roles.landing) purposes.push(tags.includes('家宽') ? 'residential_exit' : 'datacenter_exit')
  if (tags.includes('国内入口')) purposes.push('domestic_entry')
  if (tags.includes('IX') || tags.includes('IX 中转')) purposes.push('ix_relay')
  if (tags.includes('优化线路')) purposes.push('optimized_relay')
  return purposes
}
