import { Button, Card, Empty, Input, Popconfirm, Space, Tag, Typography } from 'antd'
import { ReloadOutlined } from '@ant-design/icons'

import type { ClientChainView, DashboardAgentView, GlobalDashboardView } from '../types'
import { hasSelectedTag } from '../lib/appHelpers'
import { buildCNFlowRows, filterCNFlowRows, shouldShowChainWarning, translateChainReason, uniqueCountries, uniqueEntryRelays, type CNFlowHop, type CNFlowRow } from '../lib/cnFlow'

const { Title } = Typography

export function renderCNFlowPanel(props: {
  dashboardView: GlobalDashboardView
  selectedTag: string
  selectedAgentId: string
  agents: DashboardAgentView[]
  chains: ClientChainView[]
  onSelectAgent: (agentID: string) => void
  onJumpNode: (agentID?: string, nodeLabel?: string) => void
  restrictedView?: boolean
  canOpenXUI: boolean
  onOpenXUI: () => void
  canRefreshCurrentNode: boolean
  currentNodeLoading: boolean
  onRefreshCurrentNode: () => void
  canRestartXUI: boolean
  xuiRestartLoading: boolean
  onRestartXUI: () => void
  searchText: string
  onSearchTextChange: (value: string) => void
}) {
  const {
    dashboardView,
    selectedTag,
    selectedAgentId,
    agents,
    chains,
    onSelectAgent,
    onJumpNode,
    restrictedView = false,
    canOpenXUI,
    onOpenXUI,
    canRefreshCurrentNode,
    currentNodeLoading,
    onRefreshCurrentNode,
    canRestartXUI,
    xuiRestartLoading,
    onRestartXUI,
    searchText,
    onSearchTextChange,
  } = props
  const rows = buildCNFlowRows(chains, agents, dashboardView.links)
  const selectedAgent = agents.find((agent) => agent.agent_id === selectedAgentId)
  const flowMode: 'cn' | 'agent' | 'tag' = selectedAgentId ? 'agent' : selectedTag ? 'tag' : 'cn'
  const scopedRows = selectedAgentId ? rows.filter((row) => row.rootAgentID === selectedAgentId || row.entryRelay?.agentID === selectedAgentId) : rows
  const visibleRows = filterCNFlowRows(scopedRows, searchText)
  const toolbarAgents = selectedTag ? agents.filter((agent) => hasSelectedTag(agent.tags, selectedTag)) : agents
  const headerTitle = flowMode === 'agent' ? `${selectedAgent?.agent_name || selectedAgentId} 节点客户端拓扑` : flowMode === 'tag' ? `${selectedTag} 标签链路拓扑` : 'CN 出发链路拓扑'
  const normalizedSearch = searchText.trim()

  const renderSource = (inputRows: CNFlowRow[]) => {
    const relays = uniqueEntryRelays(inputRows)
    return (
      <div className="cn-flow-source">
        {relays.length ? (
          <div className="cn-source-relays">
            {relays.map((relay) => (
              <button key={relay.key} type="button" className="cn-source-relay" onClick={() => onSelectAgent(relay.agentID)}>
                <span>转发入口</span>
                <strong>{relay.agentName || relay.agentID}</strong>
                <small>{relay.label || relay.detail || '端口转发'}</small>
              </button>
            ))}
          </div>
        ) : null}
        <div className="cn-source-orb">CN</div>
      </div>
    )
  }

  const renderAgentNode = (row: CNFlowRow) => (
    <button className="cn-flow-node agent-node" onClick={() => onSelectAgent(row.rootAgentID)}>
      <span className="node-kicker">Client</span>
      <strong>{row.rootAgentName || row.rootAgentID}</strong>
      <small>{row.rootAgentTags?.length ? row.rootAgentTags.join(' · ') : row.rootAgentID}</small>
    </button>
  )

  const renderEntryNode = (row: CNFlowRow) => (
    <button className="cn-flow-node entry-node" onClick={() => onSelectAgent(row.rootAgentID)}>
      <span className="node-kicker">Client VPS / 入站</span>
      <strong>{row.rootAgentName || row.rootAgentID}</strong>
      <small>{row.entryLabel}</small>
    </button>
  )

  const renderClientNode = (row: CNFlowRow) => (
    <div className="cn-flow-node client-node">
      <span className="node-kicker">节点客户端</span>
      <strong>{row.clientLabel}</strong>
      <small>{row.clientDetail || '未备注'}</small>
    </div>
  )

  const renderTargetNode = (hop: CNFlowHop, compact = false) =>
    hop.targetAgentID ? (
      <>
        <div className="cn-flow-arrow">→</div>
        <button className={`cn-flow-node target-node${compact ? ' compact-target-node' : ''}`} onClick={() => onJumpNode(hop.targetAgentID, hop.targetInboundLabel)}>
          <span className="node-kicker">{compact ? '后续落地点' : '下一跳 Client / 节点'}</span>
          <strong>{hop.targetAgentName || hop.targetAgentID}</strong>
          <small>
            {hop.targetInboundLabel || '-'}
            {hop.targetClientLabel ? ` · ${hop.targetClientLabel}` : hop.targetProtocol ? ` · ${hop.targetProtocol} 入站` : ''}
          </small>
        </button>
      </>
    ) : null

  const renderForwardNode = (hop: CNFlowHop) =>
    hop.targetAgentID ? (
      <button className="cn-flow-node forward-node" onClick={() => onJumpNode(hop.targetAgentID, hop.targetInboundLabel)}>
        <span className="node-kicker">转发出站 / 下一跳节点</span>
        <strong>{hop.outboundLabel}</strong>
        <small>{hop.outboundDetail}</small>
        <small>
          → {hop.targetAgentName || hop.targetAgentID}
          {hop.targetInboundLabel ? ` / ${hop.targetInboundLabel}` : ''}
          {hop.targetClientLabel ? ` · ${hop.targetClientLabel}` : hop.targetProtocol ? ` · ${hop.targetProtocol} 入站` : ''}
        </small>
      </button>
    ) : (
      <div className="cn-flow-node rule-node">
        <span className="node-kicker">本跳转发出站</span>
        <strong>{hop.outboundLabel}</strong>
        <small>{hop.outboundDetail}</small>
      </div>
    )

  const renderHopSegments = (row: CNFlowRow, showCurrentNode: boolean) =>
    row.hops.length ? (
      row.hops.map((hop, index) => {
        if (index > 0) {
          return hop.targetAgentID ? <div key={`${row.key}-${index}`} className="cn-flow-hop-group compact-hop">{renderTargetNode(hop, true)}</div> : null
        }
        return (
          <div key={`${row.key}-${index}`} className="cn-flow-hop-group">
            <div className="cn-flow-hop-label">
              <b>第 1 跳</b>
            </div>
            <div className="cn-flow-hop-body">
              {showCurrentNode ? (
                <>
                  <button className="cn-flow-node entry-node" onClick={() => onSelectAgent(hop.currentAgentID || row.rootAgentID)}>
                    <span className="node-kicker">Client VPS / 入站</span>
                    <strong>{hop.currentAgentName || hop.currentAgentID || row.rootAgentName || row.rootAgentID}</strong>
                    <small>{hop.currentInboundLabel || row.entryLabel}</small>
                  </button>
                  <div className="cn-flow-arrow">→</div>
                </>
              ) : null}
              <div className="cn-flow-arrow rule-arrow">
                <span>规则 R{hop.ruleIndex || '?'}</span>
                <em>{hop.routeScope || 'route'}</em>
              </div>
              {renderForwardNode(hop)}
            </div>
          </div>
        )
      })
    ) : (
      <>
        <div className="cn-flow-arrow rule-arrow">
          <span>规则 ?</span>
          <em>unmatched</em>
        </div>
        <div className="cn-flow-node rule-node">
          <span className="node-kicker">未匹配出站</span>
          <strong>-</strong>
          <small>未找到可展示的转发规则</small>
        </div>
      </>
    )

  const renderFlowTail = (row: CNFlowRow) => (
    <>
      {flowMode === 'cn' ? (
        <>
          {renderEntryNode(row)}
          <div className="cn-flow-arrow">→</div>
          <div className="cn-flow-hop-column cn-flow-hop-column-cn">
            {renderClientNode(row)}
            <div className="cn-flow-arrow">→</div>
            {renderHopSegments(row, false)}
          </div>
        </>
      ) : (
        <>
          {renderClientNode(row)}
          <div className="cn-flow-arrow">→</div>
          <div className="cn-flow-hop-column">{renderHopSegments(row, false)}</div>
        </>
      )}
      <div className="cn-flow-arrow final-arrow">→</div>
      <div className={`cn-flow-node country-node country-${row.exitCountryCode.toLowerCase()}`}>
        <span className="node-kicker">最终出站国家</span>
        <strong>{row.exitCountryLabel}</strong>
        <small>{row.exitReason}</small>
      </div>
      {shouldShowChainWarning(row) ? <Tag color="orange" className="cn-flow-warning">{translateChainReason(row.unresolvedReason || '')}</Tag> : null}
    </>
  )

  const groupRowsByEntry = (inputRows: CNFlowRow[]) =>
    Array.from(
      inputRows.reduce((groups, row) => {
        const key = `${row.rootAgentID}:${row.entryLabel}`
        const group = groups.get(key)
        if (group) {
          group.rows.push(row)
        } else {
          groups.set(key, { key, lead: row, rows: [row] })
        }
        return groups
      }, new Map<string, { key: string; lead: CNFlowRow; rows: CNFlowRow[] }>()),
    ).map(([, group]) => group)

  const renderEntryCluster = (group: { key: string; lead: CNFlowRow; rows: CNFlowRow[] }) => (
    <section key={group.key} className="cn-flow-entry-cluster">
      {renderEntryNode(group.lead)}
      <div className="cn-flow-arrow cluster-arrow">→</div>
      <div className="cn-flow-entry-cluster-rows">
        {group.rows.map((row) => (
          <div key={row.key} className={`cn-flow-lane${row.loopDetected ? ' loop' : ''}`}>
            {renderFlowTail(row)}
          </div>
        ))}
      </div>
    </section>
  )

  const tagAgentGroups = Array.from(
    visibleRows.reduce((groups, row) => {
      const key = row.rootAgentID
      const group = groups.get(key)
      if (group) {
        group.rows.push(row)
      } else {
        groups.set(key, { key, lead: row, rows: [row] })
      }
      return groups
    }, new Map<string, { key: string; lead: CNFlowRow; rows: CNFlowRow[] }>()),
  ).map(([, group]) => ({ ...group, entryGroups: groupRowsByEntry(group.rows) }))

  const selectedEntryGroups = groupRowsByEntry(visibleRows)

  return (
    <Card className={`cn-flow-card cn-flow-card-${flowMode}`} variant="borderless">
      <div className="cn-flow-header">
        <div>
          <div className="eyebrow">CN Access Route Map</div>
          <Title level={3}>{headerTitle}</Title>
        </div>
        <div className="cn-flow-header-actions">
          {!restrictedView ? <Space wrap className="cn-flow-header-buttons">
            <Button disabled={!canOpenXUI} onClick={onOpenXUI}>
              打开 x-ui 面板
            </Button>
            <Button icon={<ReloadOutlined />} type="primary" disabled={!canRefreshCurrentNode} loading={currentNodeLoading} onClick={onRefreshCurrentNode}>
              立即获取节点信息
            </Button>

            <Popconfirm
              title="重启 x-ui / Xray？"
              description="将通过在线 Client 的 WebSocket 执行 x-ui 服务重启；失败日志会写入操作记录。"
              okText="重启"
              cancelText="取消"
              onConfirm={onRestartXUI}
            >
              <Button danger disabled={!canRestartXUI} loading={xuiRestartLoading}>
                重启 x-ui / Xray
              </Button>
            </Popconfirm>
          </Space> : null}
          <Space wrap className="cn-flow-header-meta">
            <Tag color="cyan">链路 {dashboardView.totals.link_count}</Tag>
            <Tag color="gold">出口 {uniqueCountries(rows).length}</Tag>
            <Tag color="blue">客户端 {dashboardView.totals.client_count}</Tag>
            <Tag>节点总数 {dashboardView.totals.node_count}</Tag>
            {normalizedSearch ? <Tag color="green">匹配 {visibleRows.length}/{scopedRows.length}</Tag> : null}
          </Space>
        </div>
      </div>

      <div className="cn-flow-toolbar">
        <Input.Search
          allowClear
          className="cn-flow-search"
          value={searchText}
          placeholder="搜索客户端 / 节点 / client名称 / 域名"
          onChange={(event) => onSearchTextChange(event.target.value)}
          onSearch={onSearchTextChange}
        />
        <button className={`cn-flow-agent-filter${!selectedAgentId ? ' active' : ''}`} onClick={() => onSelectAgent('')}>
          全部链路
        </button>
        {toolbarAgents.map((agent) => (
          <button
            key={agent.agent_id}
            className={`cn-flow-agent-filter${selectedAgentId === agent.agent_id ? ' active' : ''}`}
            onClick={() => onSelectAgent(agent.agent_id)}
          >
            {agent.agent_name || agent.agent_id}
          </button>
        ))}
      </div>

      {visibleRows.length ? (
        <div className="cn-flow-map">
          {renderSource(visibleRows)}
          <div className="cn-flow-lanes">
            {flowMode === 'tag'
              ? tagAgentGroups.map((group) => (
                  <section key={group.key} className="cn-flow-agent-cluster">
                    {renderAgentNode(group.lead)}
                    <div className="cn-flow-arrow cluster-arrow">→</div>
                    <div className="cn-flow-agent-cluster-rows">
                      {group.entryGroups.map(renderEntryCluster)}
                    </div>
                  </section>
                ))
              : flowMode === 'agent'
                ? selectedEntryGroups.map(renderEntryCluster)
                : visibleRows.map((row) => (
                  <section key={row.key} className={`cn-flow-lane${row.loopDetected ? ' loop' : ''}`}>
                    {renderFlowTail(row)}
                  </section>
                  ))}
          </div>
        </div>
      ) : (
        <Empty description={normalizedSearch ? '没有匹配的客户端、节点、client 名称或域名' : '暂无可展示的 CN 访问链路'} />
      )}
    </Card>
  )
}
