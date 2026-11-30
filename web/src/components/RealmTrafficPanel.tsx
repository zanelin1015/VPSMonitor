import { Alert, Col, Row, Space, Statistic, Table, Typography } from 'antd'
import type { ColumnsType } from 'antd/es/table'
import type { RealmTrafficUsage, RealmTrafficUsageResponse } from '../types'
import { formatBytes } from '../lib/traffic'
import { formatDateTime } from '../lib/appHelpers'
import { formatRealmEndpoint } from '../lib/managedConfigHelpers'
import { listPagination } from '../lib/pagination'

const { Text } = Typography

const columns: ColumnsType<RealmTrafficUsage> = [
  { title: 'Realm 规则', key: 'name', render: (_, item) => <Space direction="vertical" size={0}><Text strong>{item.name || item.rule_id}</Text><Text type="secondary">{formatRealmEndpoint(item.listen_address, item.listen_port)} · {item.network}</Text></Space> },
  { title: '上行', dataIndex: 'upload_bytes', width: 140, render: formatBytes, sorter: (a, b) => a.upload_bytes - b.upload_bytes },
  { title: '下行', dataIndex: 'download_bytes', width: 140, render: formatBytes, sorter: (a, b) => a.download_bytes - b.download_bytes },
  { title: '合计', dataIndex: 'total_bytes', width: 140, render: formatBytes, defaultSortOrder: 'descend', sorter: (a, b) => a.total_bytes - b.total_bytes },
  { title: '统计起点', dataIndex: 'first_observed_at', width: 185, render: (value: string) => formatDateTime(value) },
  { title: '最近采集', dataIndex: 'last_observed_at', width: 185, render: (value: string) => formatDateTime(value) },
]

export function RealmTrafficPanel({ data, loading }: { data?: RealmTrafficUsageResponse; loading: boolean }) {
  const items = data?.items || []
  const totals = items.reduce((sum, item) => ({ up: sum.up + item.upload_bytes, down: sum.down + item.download_bytes }), { up: 0, down: 0 })

  return <Space direction="vertical" size="middle" style={{ width: '100%' }}>
    {data && <>
      {!data.reported && <Alert showIcon type="info" message="尚未上报 Realm 流量。请更新 Client，并在 Realm 转发配置中开启“统计端口流量”后保存。" />}
      {data.reported && !data.enabled && <Alert showIcon type="info" message="当前未启用采集；已记录的历史流量仍可查询。" />}
      {data.error && <Alert showIcon type="warning" message={data.error} />}
    </>}
    {items.length > 0 && <Row gutter={[16, 16]}>
      <Col xs={24} md={8}><Statistic title="Realm 端口上行" value={formatBytes(totals.up)} /></Col>
      <Col xs={24} md={8}><Statistic title="Realm 端口下行" value={formatBytes(totals.down)} /></Col>
      <Col xs={24} md={8}><Statistic title="Realm 端口合计" value={formatBytes(totals.up + totals.down)} /></Col>
    </Row>}
    <Table rowKey="key" columns={columns} dataSource={items} loading={loading} pagination={listPagination} scroll={{ x: 1000 }} locale={{ emptyText: '暂无已采集的 Realm 流量数据' }} />
    <Text type="secondary">上行是发往 Realm 监听端口的流量，下行是该端口返回客户端的流量。</Text>
  </Space>
}
