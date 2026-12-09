import { useEffect, useState } from 'react'
import { Alert, Button, Card, Segmented, Space, Table, Tag, Typography } from 'antd'
import type { ColumnsType } from 'antd/es/table'
import { fetchJSON } from '../lib/api'
import { formatDateTime } from '../lib/appHelpersFormatting'
import { carrierNames, formatProbeCity, routeDirections, routePathStatusLabels, type AgentRoutePathSummary } from '../lib/networkProbe'

interface NetworkPath extends AgentRoutePathSummary {
  city?: string
  source_asn?: number
  target?: string
  stats?: { average_ms?: number; loss: number }
  hops?: { ip: string; asn?: number }[]
  route_type?: 'optimized' | 'standard' | 'unknown'
  error?: string
}

interface RouteRetryResult {
  checked: number
  failures?: Array<Pick<NetworkPath, 'carrier' | 'direction'> & { reason: string; kept_previous_line?: boolean }>
}

interface NetworkTestView {
  target: string
  unavailable?: string
  can_retry: boolean
  retrying: boolean
  retry_blocked?: string
  run?: {
    target: string
    started_at: string
    completed_at?: string
    issues?: string[]
    results?: NetworkPath[]
    last_retry?: RouteRetryResult
  }
}

function RouteRetrySummary({ result }: { result: RouteRetryResult }) {
  const failures = result.failures || []
  if (!result.checked) return <Alert type="warning" showIcon message="最近一次重试未取得检测结果" />
  if (!failures.length) return <Alert type="success" showIcon message={`最近一次重试的 ${result.checked} 项全部通过`} />
  return <Alert
    type="warning"
    showIcon
    message={`最近一次重试有 ${failures.length} 项未通过`}
    description={<ul style={{ margin: 0, paddingInlineStart: '1.5em' }}>
      {failures.map(failure => (
        <li key={`${failure.carrier}-${failure.direction}`}>
          <strong>{carrierNames[failure.carrier]}{routeDirections[failure.direction]?.name}</strong>
          {' · '}{failure.reason}
          {failure.kept_previous_line ? <Typography.Text type="secondary">（已保留此前识别的线路）</Typography.Text> : null}
        </li>
      ))}
    </ul>}
  />
}

export function AgentRouteCheckPanel({ agentID, active }: { agentID: string; active: boolean }) {
  const [family, setFamily] = useState<'IPv4' | 'IPv6'>('IPv4')
  return <Card size="small" title="线路识别结果" extra={
    <Segmented size="small" aria-label="IP 版本" options={['IPv4', 'IPv6']} value={family} onChange={setFamily} />
  }>
    <AgentRouteCheck key={`${agentID}-${family}`} agentID={agentID} active={active} family={family} />
  </Card>
}

function AgentRouteCheck({ agentID, active, family }: { agentID: string; active: boolean; family: 'IPv4' | 'IPv6' }) {
  const endpoint = `/api/v1/agents/${encodeURIComponent(agentID)}/network-tests/route${family === 'IPv6' ? '?family=ipv6' : ''}`
  const [view, setView] = useState<NetworkTestView>()
  const [error, setError] = useState('')
  const [retryError, setRetryError] = useState('')
  const [retrySubmitting, setRetrySubmitting] = useState(false)
  const [refresh, setRefresh] = useState(0)
  const running = !!view?.run && !view.run.completed_at

  useEffect(() => {
    if (!active) return
    const controller = new AbortController()
    let timer: ReturnType<typeof setTimeout>
    async function load() {
      try {
        const result = await fetchJSON<NetworkTestView>(endpoint, { signal: controller.signal })
        if (controller.signal.aborted) return
        setView(result)
        setError('')
        if (result.retrying || !result.run?.completed_at) timer = setTimeout(load, result.run ? 3000 : 20000)
      } catch (error) {
        if (controller.signal.aborted) return
        setError(error instanceof Error ? error.message : '读取测试结果失败')
        timer = setTimeout(load, 20000)
      }
    }
    void load()
    return () => {
      controller.abort()
      clearTimeout(timer)
    }
  }, [endpoint, active, refresh])

  async function retryFailedPaths() {
    if (!view?.can_retry || retrySubmitting) return
    setRetrySubmitting(true)
    setRetryError('')
    try {
      setView(await fetchJSON<NetworkTestView>(endpoint, { method: 'POST' }))
    } catch (error) {
      setRetryError(error instanceof Error ? error.message : '发起线路重试失败')
    } finally {
      setRetrySubmitting(false)
      setRefresh(current => current + 1)
    }
  }

  const columns: ColumnsType<NetworkPath> = [
    { title: '运营商', key: 'carrier', width: 82, render: (_, row) => carrierNames[row.carrier] },
    { title: '方向', key: 'direction', width: 72, render: (_, row) => <span title={routeDirections[row.direction]?.path}>{routeDirections[row.direction]?.name || '方向未知'}</span> },
    {
      title: '线路类型',
      key: 'route',
      render: (_: unknown, row: NetworkPath) => (
        <Space size={[4, 4]} wrap>
          {row.lines?.length
            ? row.lines.map(line => <Tag color={row.route_type === 'optimized' ? 'blue' : undefined} key={line}>{line}</Tag>)
            : <Typography.Text type="secondary">{row.status === 'failed' ? '—' : '未识别'}</Typography.Text>}
        </Space>
      ),
    },
    { title: '平均 RTT', key: 'rtt', width: 108, render: (_, row) => row.stats?.average_ms == null ? '—' : `${row.stats.average_ms.toFixed(1)} ms` },
    { title: '丢包', key: 'loss', width: 76, render: (_, row) => row.stats ? `${row.stats.loss.toFixed(0)}%` : '—' },
    {
      title: '状态',
      key: 'status',
      render: (_, row) => <span title={row.error}>{row.status === 'completed' && !row.stats ? '已取得跳点' : routePathStatusLabels[row.status]}</span>,
    },
  ]

  const target = view?.run?.target || view?.target
  const retrying = retrySubmitting || !!view?.retrying
  return (
    <Space direction="vertical" size="middle" style={{ width: '100%' }}>
      <Space size="middle" wrap>
        {target ? <Typography.Text>检测入口 <Typography.Text code>{target}</Typography.Text></Typography.Text> : null}
        {view?.can_retry || retrying ? <Button size="small" loading={retrying} onClick={() => void retryFailedPaths()}>重试失败项</Button> : null}
      </Space>
      {retryError || error ? <Alert type="error" showIcon message={retryError || error} /> : null}
      {view?.retry_blocked ? <Typography.Text type="secondary">{view.retry_blocked}</Typography.Text> : null}
      {view?.unavailable ? <Typography.Text type="secondary">{view.unavailable}</Typography.Text> : null}
      {view && !view.run && !view.unavailable ? <Typography.Text type="secondary">暂无自动首检记录</Typography.Text> : null}
      {running ? <Typography.Text type="secondary">Server 正在进行线路首检</Typography.Text> : null}
      {view?.retrying ? <Typography.Text type="secondary">正在重试失败或未识别的线路</Typography.Text> : null}
      {view?.run?.completed_at ? (
        <>
          <Typography.Text type="secondary">最近检测完成于 {formatDateTime(view.run.completed_at)}</Typography.Text>
          {view.run.last_retry ? <RouteRetrySummary result={view.run.last_retry} />
            : view.run.issues?.length ? <Alert type="warning" showIcon message={view.run.issues.join('；')} /> : null}
          {view.run.results?.length ? <Table<NetworkPath>
            size="small"
            columns={columns}
            rowKey={row => `${row.carrier}-${row.direction}`}
            dataSource={view.run.results || []}
            pagination={false}
            scroll={{ x: 640 }}
            expandable={{
              rowExpandable: row => !!(row.target || row.city || row.hops?.length),
              expandedRowRender: row => (
                <Space direction="vertical" size="small">
                  <Typography.Text>测试端点 {[formatProbeCity(row.city), row.target, row.source_asn ? `AS${row.source_asn}` : ''].filter(Boolean).join(' · ')}</Typography.Text>
                  {row.hops?.length ? <Typography.Text code style={{ overflowWrap: 'anywhere' }}>
                    {row.hops.map(hop => hop.ip ? [hop.ip, hop.asn && `AS${hop.asn}`].filter(Boolean).join(' ') : '*').join(' → ')}
                  </Typography.Text> : null}
                </Space>
              ),
            }}
          /> : null}
        </>
      ) : null}
    </Space>
  )
}
