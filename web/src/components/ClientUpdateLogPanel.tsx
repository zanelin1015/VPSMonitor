import { useEffect, useState } from 'react'
import { Alert, Button, Collapse, Input, Select, Space, Table, Tag, Typography } from 'antd'
import type { ClientUpdateLog, UpdateAgentStatus } from '../types'
import { fetchJSON } from '../lib/api'
import { clientUpdateResult, filterClientUpdateLogs } from '../lib/clientUpdateLogs'
import { listPagination } from '../lib/pagination'

const date = (value?: string) => value ? new Date(value).toLocaleString('zh-CN', { timeZone: 'Asia/Shanghai', hour12: false }) : '-'

export function ClientUpdateLogPanel({ batchId, initialLogs }: {
  batchId?: string
  initialLogs?: ClientUpdateLog[]
}) {
  const [logs, setLogs] = useState<ClientUpdateLog[]>(initialLogs || [])
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [query, setQuery] = useState('')
  const [result, setResult] = useState('all')
  const [refreshCount, setRefreshCount] = useState(0)

  useEffect(() => {
    const controller = new AbortController()
    const endpoint = '/api/v1/admin/updates/client-logs'
    const url = batchId ? `${endpoint}?batch_id=${encodeURIComponent(batchId)}` : endpoint
    let inFlight = false
    const refresh = async () => {
      if (inFlight) return
      inFlight = true
      try {
        const response = await fetchJSON<{ items: ClientUpdateLog[] }>(url, { signal: controller.signal })
        if (controller.signal.aborted) return
        const items = response.items || []
        setLogs(batchId ? items.filter((log) => log.batch_id === batchId) : items)
        setError('')
      } catch (err) {
        if (!controller.signal.aborted) setError(err instanceof Error ? err.message : '读取 Client 升级日志失败')
      } finally {
        inFlight = false
        if (!controller.signal.aborted) setLoading(false)
      }
    }
    setLoading(true)
    void refresh()
    const timer = window.setInterval(() => void refresh(), 10000)
    return () => {
      controller.abort()
      window.clearInterval(timer)
    }
  }, [batchId, refreshCount])

  return <Space direction="vertical" size="middle" style={{ width: '100%', minWidth: 0 }}>
    <Space wrap>
      <Input.Search allowClear placeholder="搜索 Client / 版本 / 原因 / 批次" value={query} onChange={(e) => setQuery(e.target.value)} style={{ width: 300, maxWidth: '100%' }} />
      <Select value={result} onChange={setResult} style={{ width: 145 }} options={[
        { value: 'all', label: '全部结果' }, { value: 'skipped', label: '只看跳过' }, { value: 'failed', label: '失败 / 未确认' }, { value: 'dispatched', label: '已下发 / 执行中' }, { value: 'confirmed', label: '升级成功' },
      ]} />
      <Button onClick={() => setRefreshCount((count) => count + 1)} loading={loading}>刷新日志</Button>
    </Space>
    {error && <Alert type="error" showIcon message="读取升级日志失败" description={error} />}
    <div style={{ width: '100%', minWidth: 0, maxWidth: '100%' }}>
      <Table<ClientUpdateLog> size="small" loading={loading} dataSource={filterClientUpdateLogs(logs, query, result)} rowKey="id" pagination={listPagination} scroll={{ x: 1230 }} locale={{ emptyText: '暂无升级日志' }} columns={[
        { title: 'Client', width: 210, fixed: 'left', render: (_, log) => <><Typography.Text strong>{log.agent_name || log.agent_id}</Typography.Text>{log.force && <Tag color="volcano" style={{ marginLeft: 6 }}>强制</Tag>}<br /><Typography.Text type="secondary">{log.agent_id}</Typography.Text><br />{log.os || '未知系统'} / {log.arch || '未知架构'}</> },
        { title: '记录时间 / 批次', width: 205, render: (_, log) => <>{date(log.created_at)}<br /><Typography.Text type="secondary">{log.batch_id.slice(0, 8)}</Typography.Text>{!!log.action_id && <><br />任务 #{log.action_id}</>}</> },
        { title: '原版本 → 目标版本', width: 175, render: (_, log) => <>{log.version || '未知'} → {log.target_version}</> },
        { title: '结果', width: 160, render: (_, log) => <Tag color={clientUpdateResult(log).color}>{clientUpdateResult(log).label}</Tag> },
        { title: '详情 / 跳过原因', width: 310, render: (_, log) => <>{clientUpdateResult(log).detail}{log.claimed_at && <div className="muted-line">领取：{date(log.claimed_at)}</div>}{log.completed_at && <div className="muted-line">回执：{date(log.completed_at)}</div>}{log.confirmed_at && <div className="muted-line">版本确认：{date(log.confirmed_at)}</div>}</> },
      ]} />
    </div>
  </Space>
}

export function ClientUpdateEligibility({ candidates, targetVersion }: { candidates: UpdateAgentStatus[]; targetVersion: string }) {
  if (!candidates.length) return null
  return <Collapse items={[{
    key: 'eligibility', label: `当前升级检查结果（${candidates.length} 台）`,
    children: <Table<UpdateAgentStatus> size="small" dataSource={candidates} rowKey="agent_id" pagination={listPagination} scroll={{ x: 950 }} columns={[
      { title: 'Client', width: 210, render: (_, client) => <>{client.agent_name || client.agent_id}<br /><Typography.Text type="secondary">{client.agent_id}</Typography.Text></> },
      { title: '当前 → 目标版本', width: 180, render: (_, client) => <>{client.version || '未知'} → {targetVersion}</> },
      { title: '检查结果', width: 130, render: (_, client) => <Tag color={client.update_available ? 'blue' : 'default'}>{client.update_available ? '可在线升级' : '不可升级 / 无需升级'}</Tag> },
      { title: '原因', dataIndex: 'reason', width: 370 },
    ]} />,
  }]} />
}
