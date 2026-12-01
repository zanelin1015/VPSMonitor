import { Card, Empty, Space, Tag, Typography } from 'antd'

import type { GlobalDashboardView, TopologyLinkView } from '../types'
import { confidenceLabel } from '../lib/appHelpers'

const { Text, Title } = Typography

export function AgentConnectionOverview({ dashboardView, agentID, links, showMatchedLinks }: {
  dashboardView: GlobalDashboardView | null
  agentID: string
  links: TopologyLinkView[]
  showMatchedLinks: boolean
}) {
  if (!dashboardView) {
    return <Empty description="暂无总览数据" />
  }
  const agent = dashboardView.agents.find((item) => item.agent_id === agentID)
  const realmRules = (agent?.entry?.port_forwarding?.rules || []).filter((rule) => rule.enabled !== false)

  return (
    <Space direction="vertical" size="middle" style={{ width: '100%' }}>
      <Card className="config-section-card" variant="borderless">
        <Title level={4}>当前 Client Realm 原始转发</Title>
        {realmRules.length ? (
          <div className="topology-link-list">
            {realmRules.map((rule, index) => (
              <section key={rule.id || `${rule.listen_port || 0}-${rule.target_address || ''}-${rule.target_port || 0}-${index}`} className="topology-link-card">
                <div className="topology-link-row">
                  <Text strong>{rule.name || rule.id || `realm ${rule.listen_port || '-'}`}</Text>
                  <Tag color="gold">{formatRealmRuleEndpoint(rule.listen_address || '0.0.0.0', rule.listen_port)}</Tag>
                  <span className="topology-arrow">→</span>
                  <Text strong>{formatRealmRuleEndpoint(rule.target_address || '-', rule.target_port)}</Text>
                  <Tag color="cyan">{realmNetworkLabel(rule.network)}</Tag>
                </div>
                {rule.note ? <div className="muted-line">{rule.note}</div> : null}
              </section>
            ))}
          </div>
        ) : (
          <Empty description="当前 Client 暂无 Realm 转发配置" />
        )}
      </Card>

      {showMatchedLinks ? (
        <Card className="config-section-card" variant="borderless">
          <Title level={4}>当前 Client 已匹配链路</Title>
          {links.length ? (
            <div className="topology-link-list">
              {links.map((link) => (
                <section key={link.key} className="topology-link-card">
                  <div className="topology-link-row">
                    <Text strong>{link.source.agent_name || link.source.agent_id}</Text>
                    <Tag color="gold">{link.source.outbound_tag || '-'}</Tag>
                    <span className="topology-arrow">→</span>
                    <Text strong>{link.target.agent_name || link.target.agent_id}</Text>
                    <Tag color="cyan">{link.target.inbound_name || link.target.inbound_tag || '-'}</Tag>
                  </div>
                  <div className="muted-line">
                    {link.source.target || '-'} → {link.target.entry_addresses?.[0] || link.target.domains?.[0] || link.target.ips?.[0] || '-'}:{link.target.port || 0}
                  </div>
                  {link.source.resolved_ips?.length || link.target.resolved_ips?.length ? (
                    <div className="muted-line">
                      解析 IP: {(link.source.resolved_ips || []).join(', ') || '-'} → {(link.target.resolved_ips || []).join(', ') || '-'}
                    </div>
                  ) : null}
                  <div className="muted-line">
                    {link.match_reason || '-'} · {confidenceLabel(link.match_confidence)} · score {link.match_score}
                  </div>
                  {link.match_explanation ? <div className="muted-line">{link.match_explanation}</div> : null}
                </section>
              ))}
            </div>
          ) : (
            <Empty description="当前没有自动匹配上的跨 client 出站链路" />
          )}
        </Card>
      ) : null}
    </Space>
  )
}

function formatRealmRuleEndpoint(host?: string, port?: number): string {
  const normalizedHost = (host || '').trim() || '-'
  return port ? `${normalizedHost}:${port}` : normalizedHost
}

function realmNetworkLabel(network?: string): string {
  const value = (network || '').trim().toLowerCase()
  if (value === 'udp') return 'UDP'
  if (value === 'tcp') return 'TCP'
  return 'TCP + UDP'
}
