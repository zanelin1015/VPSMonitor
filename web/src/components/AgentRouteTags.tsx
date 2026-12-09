import { Tag, Typography } from 'antd'
import { showsAgentRouteTypes } from '../lib/agentClassification'
import { carrierNames, routeDirections, routePathStatusLabels, type AgentRoutePathSummary, type NetworkCarrier } from '../lib/networkProbe'
import type { DashboardAgentView } from '../types'

const carriers = Object.keys(carrierNames) as NetworkCarrier[]
const directions = ['forward', 'return'] as const

export function AgentRouteTags({ agent }: { agent: DashboardAgentView }) {
  if (!showsAgentRouteTypes(agent)) return null
  const paths = agent.route_paths || []
  const legacyLines = agent.entry?.classification?.network_lines || []
  const legacyTags = legacyLines.length ? (
      <div className="agent-route-tag-group" role="group" aria-label="方向未知">
        <Typography.Text type="secondary" className="agent-route-tag-caption">方向未知</Typography.Text>
        <div className="agent-route-tag-items">
          {legacyLines.map(line => <Tag key={line}>{line}</Tag>)}
        </div>
      </div>
  ) : null
  if (!paths.length) return legacyTags

  const ipv4 = paths.filter(item => item.ip_version !== 6)
  const ipv6 = paths.filter(item => item.ip_version === 6)
  return <div className="agent-route-tag-groups">
    {ipv4.length ? <RouteGroups paths={ipv4} family={ipv6.length ? 'IPv4' : ''} /> : legacyTags}
    {ipv6.length ? <RouteGroups paths={ipv6} family="IPv6" /> : null}
  </div>
}

function RouteGroups({ paths, family }: { paths: AgentRoutePathSummary[]; family: string }) {
  return <>
    {directions.map(direction => {
      const { name, path } = routeDirections[direction]
      const label = family ? `${family} ${name}` : name
      const group = paths.filter(item => item.direction === direction)
      return (
        <div className="agent-route-tag-group" key={direction} title={path} role="group" aria-label={`${label} · ${path}`}>
          <Typography.Text type="secondary" className="agent-route-tag-caption">{label}</Typography.Text>
          <div className="agent-route-tag-items">
            {carriers.map(carrier => {
              const result = group.find(item => item.carrier === carrier)
              return result ? <CarrierRouteTag key={carrier} result={result} /> : null
            })}
            {!group.length ? <Typography.Text type="secondary">暂无记录</Typography.Text> : null}
          </div>
        </div>
      )
    })}
  </>
}

function CarrierRouteTag({ result }: { result: AgentRoutePathSummary }) {
  const lines = result.lines || []
  const carrier = carrierNames[result.carrier]
  const prefix = carrier + ' '
  const status = routePathStatusLabels[result.status]
  const detail = lines.length
    ? lines.map(line => line.startsWith(prefix) ? line.slice(prefix.length) : line).join(' + ')
    : result.status === 'completed' ? '未识别' : status
  const hasWarning = result.status !== 'completed'
  return (
    <Tag color={hasWarning ? 'orange' : lines.length ? 'cyan' : undefined} title={hasWarning && lines.length ? `${detail} · ${status}` : detail}>
      {carrier} {detail}
    </Tag>
  )
}
