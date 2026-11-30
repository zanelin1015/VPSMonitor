import { Alert, Button, Col, Row, Select, Space, Statistic, Table, Tag, Typography } from 'antd'
import type { ColumnsType } from 'antd/es/table'
import type { NetworkInterfaceTrafficResponse, NetworkInterfaceTrafficUsage } from '../types'
import { networkInterfaceTrafficValue, selectNetworkInterface, type NetworkInterfaceTrafficMode } from '../lib/networkInterfaceTraffic'
import { formatBytes } from '../lib/traffic'
import { formatDateTime } from '../lib/appHelpers'
import { listPagination } from '../lib/pagination'

const { Text } = Typography
const modeLabels = { both: '双向（接收＋发送）', received: '单向接收 RX', sent: '单向发送 TX' }
const kinds: Record<string, string> = { physical: '设备网卡', virtual: '虚拟接口', bridge: '网桥', bond: '聚合接口', loopback: '回环' }

interface Props {
  data?: NetworkInterfaceTrafficResponse
  loading: boolean
  interfaceKey?: string
  onInterfaceChange: (key?: string) => void
  mode: NetworkInterfaceTrafficMode
  onModeChange: (mode: NetworkInterfaceTrafficMode) => void
}

export function NetworkInterfaceTrafficPanel({ data, loading, interfaceKey, onInterfaceChange, mode, onModeChange }: Props) {
  const items = data?.items || []
  const selected = selectNetworkInterface(items, interfaceKey)
  const columns: ColumnsType<NetworkInterfaceTrafficUsage> = [
    { title: '网卡', key: 'name', width: 240, render: (_, item) => <Space direction="vertical" size={0}><Space wrap><Text strong>{item.name}</Text>{item.primary && <Tag color="blue">主出网卡</Tag>}<Tag>{kinds[item.kind] || item.kind}</Tag></Space>{item.mac && <Text type="secondary">{item.mac}</Text>}</Space> },
    { title: '最近状态', key: 'status', width: 130, render: (_, item) => <Tag color={!item.present ? 'default' : item.up ? 'green' : 'orange'}>{!item.present ? '本次未上报' : item.up ? '已启用' : '未启用'}</Tag> },
    { title: '接收 RX', dataIndex: 'received_bytes', width: 130, render: formatBytes, sorter: (a, b) => a.received_bytes - b.received_bytes },
    { title: '发送 TX', dataIndex: 'sent_bytes', width: 130, render: formatBytes, sorter: (a, b) => a.sent_bytes - b.sent_bytes },
    { title: '统计起点', dataIndex: 'first_observed_at', width: 185, render: (value: string) => formatDateTime(value) },
    { title: '最近采集', dataIndex: 'last_observed_at', width: 185, render: (value: string) => formatDateTime(value) },
  ]

  return <Space direction="vertical" size="middle" style={{ width: '100%' }}>
    {data && <>
      {!data.reported && <Alert showIcon type="info" message="尚未上报逐网卡数据，请更新 Client；自动发现后将开始保存周期流量。" />}
      {data.error && <Alert showIcon type="warning" message="最近一次网卡采集失败，当前展示已保存的历史" description={data.error} />}
      {!!data.warnings?.length && <Alert showIcon type="warning" message="部分网卡本次未采集" description={data.warnings.join('；')} />}
    </>}
    {items.length > 0 && <Space wrap>
      <Text>{selected ? `统计网卡 ${selected.name}` : '请选择要统计的网卡'}</Text>
      <Select<NetworkInterfaceTrafficMode> aria-label="网卡流量统计口径" value={mode} onChange={onModeChange} style={{ width: 200 }} options={Object.entries(modeLabels).map(([value, label]) => ({ value: value as NetworkInterfaceTrafficMode, label }))} />
      {interfaceKey && <Button onClick={() => onInterfaceChange()}>恢复自动选择</Button>}
    </Space>}
    {selected && <Row gutter={[16, 16]}>
      <Col xs={24} md={8}><Statistic title="接收 RX" value={formatBytes(selected.received_bytes)} /></Col>
      <Col xs={24} md={8}><Statistic title="发送 TX" value={formatBytes(selected.sent_bytes)} /></Col>
      <Col xs={24} md={8}><Statistic title={modeLabels[mode]} value={formatBytes(networkInterfaceTrafficValue(selected, mode))} /></Col>
    </Row>}
    <Table rowKey="key" columns={columns} dataSource={items} loading={loading} pagination={listPagination} scroll={{ x: 1000 }}
      rowSelection={{ type: 'radio', selectedRowKeys: selected ? [selected.key] : [], onChange: values => onInterfaceChange(values[0] == null ? undefined : String(values[0])) }}
      locale={{ emptyText: '暂无逐网卡采集记录' }} />
  </Space>
}
