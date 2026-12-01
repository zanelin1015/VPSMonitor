import { Empty, Input, Space } from 'antd'
import type { TabsProps } from 'antd'
import type { ColumnsType } from 'antd/es/table'

import { AgentClientList } from './AgentClientTables'
import { renderNodeClientHierarchySections, type RealmForwardClientView, type RealmForwardNodeView } from './AgentDetailHelpers'

export function buildForwardClientTabs({
  kind, nodes, clientCount, filteredClients, nodeColumns, clientColumns,
  agentID, selectedNodeAnchor, scrollWidth, compact, search, onSearchChange,
}: {
  kind: 'realm' | 'haproxy'
  nodes: RealmForwardNodeView[]
  clientCount: number
  filteredClients: RealmForwardClientView[]
  nodeColumns: ColumnsType<RealmForwardNodeView>
  clientColumns: ColumnsType<RealmForwardClientView>
  agentID: string
  selectedNodeAnchor: string
  scrollWidth: number
  compact: boolean
  search: string
  onSearchChange: (value: string) => void
}): NonNullable<TabsProps['items']> {
  const name = kind === 'realm' ? 'Realm' : 'HAProxy'
  return [
    {
      key: kind + '-nodes',
      label: `节点 (${nodes.length})`,
      children: nodes.length
        ? renderNodeClientHierarchySections(nodes, filteredClients, nodeColumns, agentID, selectedNodeAnchor, scrollWidth)
        : <Empty description={`暂无通过 ${name} 转发命中的节点`} />,
    },
    {
      key: kind + '-clients',
      label: `客户端 (${clientCount})`,
      children: clientCount ? (
        <Space direction="vertical" style={{ width: '100%' }} size="middle">
          <Input.Search allowClear style={{ minWidth: 280 }} placeholder={`按邮箱、备注、节点标签筛选 ${name} 命中客户端`}
            value={search} onChange={event => onSearchChange(event.target.value)} />
          <AgentClientList key={agentID} columns={clientColumns} dataSource={filteredClients} search={search} compact={compact} forwardScrollWidth={scrollWidth} />
        </Space>
      ) : <Empty description={`暂无通过 ${name} 转发命中的客户端`} />,
    },
  ]
}
