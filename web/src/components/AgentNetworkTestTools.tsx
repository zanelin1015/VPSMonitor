import { useEffect, useState } from 'react'
import { Alert, Button, Checkbox, Modal, Space, Table, Tag, Typography } from 'antd'
import type { ColumnsType } from 'antd/es/table'
import { ApiOutlined, RadarChartOutlined } from '@ant-design/icons'
import { fetchJSON } from '../lib/api'
import { formatDateTime } from '../lib/appHelpersFormatting'

type TestKind = 'route' | 'ping'

interface NetworkPath {
  carrier: 'telecom' | 'unicom' | 'mobile'
  direction: 'forward' | 'return'
  city?: string
  source_asn?: number
  target?: string
  stats?: { average_ms?: number; loss: number }
  hops?: { ip: string; asn?: number }[]
  route_type?: 'optimized' | 'standard' | 'unknown'
  lines?: string[]
  error?: string
}

interface NetworkTestView {
  target: string
  run?: {
    target: string
    started_at: string
    completed_at?: string
    include_return: boolean
    results?: NetworkPath[]
  }
}

const carrierNames = { telecom: '电信', unicom: '联通', mobile: '移动' }
const testNames = { route: '线路检测', ping: '在线 Ping' }

export function AgentNetworkTestTools({ agentID }: { agentID: string }) {
  const [kind, setKind] = useState<TestKind | null>(null)
  return <>
    <Button icon={<RadarChartOutlined />} onClick={() => setKind('route')}>线路检测</Button>
    <Button icon={<ApiOutlined />} onClick={() => setKind('ping')}>在线 Ping</Button>
    {kind ? (
      <Modal title={testNames[kind]} open width={880} footer={null} onCancel={() => setKind(null)}>
        <NetworkTestPanel key={kind} agentID={agentID} kind={kind} />
      </Modal>
    ) : null}
  </>
}

function NetworkTestPanel({ agentID, kind }: { agentID: string; kind: TestKind }) {
  const endpoint = `/api/v1/agents/${encodeURIComponent(agentID)}/network-tests/${kind}`
  const [view, setView] = useState<NetworkTestView>()
  const [includeReturn, setIncludeReturn] = useState(false)
  const [submitting, setSubmitting] = useState(false)
  const [error, setError] = useState('')
  const running = !!view?.run && !view.run.completed_at

  useEffect(() => {
    const controller = new AbortController()
    let timer: ReturnType<typeof setTimeout>
    async function load() {
      try {
        const result = await fetchJSON<NetworkTestView>(endpoint, { signal: controller.signal })
        if (controller.signal.aborted) return
        setView(result)
        setError('')
        if (result.run && !result.run.completed_at) timer = setTimeout(load, 1600)
      } catch (error) {
        if (controller.signal.aborted) return
        setError(error instanceof Error ? error.message : '读取测试结果失败')
        if (running) timer = setTimeout(load, 3000)
      }
    }
    void load()
    return () => {
      controller.abort()
      clearTimeout(timer)
    }
  }, [endpoint, running])

  async function start() {
    setSubmitting(true)
    setError('')
    try {
      const result = await fetchJSON<NetworkTestView>(endpoint, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ include_return: includeReturn }),
      })
      setView(result)
    } catch (error) {
      setError(error instanceof Error ? error.message : '运行测试失败')
    } finally {
      setSubmitting(false)
    }
  }

  const columns: ColumnsType<NetworkPath> = [
    { title: '运营商', key: 'carrier', width: 82, render: (_, row) => carrierNames[row.carrier] },
    { title: '方向', key: 'direction', width: 72, render: (_, row) => row.direction === 'forward' ? '去程' : '回程' },
    ...(kind === 'route' ? [{
      title: '线路类型',
      key: 'route',
      render: (_: unknown, row: NetworkPath) => (
        <Space size={[4, 4]} wrap>
          <Tag color={row.route_type === 'optimized' ? 'blue' : undefined}>
            {row.route_type === 'optimized' ? '优化线路' : row.route_type === 'standard' ? '普通线路' : '待确认'}
          </Tag>
          {row.lines?.map(line => <Tag key={line}>{line}</Tag>)}
        </Space>
      ),
    }] : []),
    { title: '平均 RTT', key: 'rtt', width: 108, render: (_, row) => row.stats?.average_ms == null ? '—' : `${row.stats.average_ms.toFixed(1)} ms` },
    { title: '丢包', key: 'loss', width: 76, render: (_, row) => row.stats ? `${row.stats.loss.toFixed(0)}%` : '—' },
    { title: '状态', key: 'status', render: (_, row) => row.error || (row.stats?.loss === 100 ? '目标未响应' : row.stats ? '已完成' : '已取得跳点') },
  ]

  return (
    <Space direction="vertical" size="middle" style={{ width: '100%' }}>
      {view?.target ? <Typography.Text>公网入口 <Typography.Text code>{view.target}</Typography.Text></Typography.Text> : null}
      {view && !view.target ? <Alert type="warning" showIcon message="请先在 Client 连接中配置公网入口" /> : null}
      <Typography.Text type="secondary">
        去程由 Globalping 国内三网探针发起，测试目标和结果可公开访问。
        {kind === 'route' ? '回程由当前 Client 发起，线路类型按逐跳 ASN 自动保存。' : '启用回程后，当前 Client 会向国内三网测试端点发起 Ping。'}
      </Typography.Text>
      <Space wrap>
        <Button type="primary" loading={submitting || running} disabled={!view?.target} onClick={() => void start()}>
          {kind === 'route' ? '检测去程和回程' : '开始 Ping'}
        </Button>
        {kind === 'ping' ? (
          <Checkbox checked={includeReturn} disabled={submitting || running} onChange={event => setIncludeReturn(event.target.checked)}>同时测回程</Checkbox>
        ) : null}
      </Space>
      {error ? <Alert type="error" showIcon message={error} /> : null}
      {running ? <Typography.Text type="secondary">正在测试，关闭窗口后仍可回来查看结果。</Typography.Text> : null}
      {view?.run?.completed_at ? (
        <>
          <Typography.Text type="secondary">测试完成于 {formatDateTime(view.run.completed_at)}</Typography.Text>
          <Table<NetworkPath>
            size="small"
            columns={columns}
            rowKey={row => `${row.carrier}-${row.direction}`}
            dataSource={view.run.results || []}
            pagination={false}
            scroll={{ x: kind === 'route' ? 640 : 430 }}
            expandable={{
              rowExpandable: row => !!(row.target || row.city || row.hops?.length),
              expandedRowRender: row => (
                <Space direction="vertical" size="small">
                  <Typography.Text>测试端点 {[row.city, row.target, row.source_asn ? `AS${row.source_asn}` : ''].filter(Boolean).join(' · ')}</Typography.Text>
                  {row.hops?.length ? <Typography.Text code style={{ overflowWrap: 'anywhere' }}>
                    {row.hops.map(hop => hop.ip ? [hop.ip, hop.asn && `AS${hop.asn}`].filter(Boolean).join(' ') : '*').join(' → ')}
                  </Typography.Text> : null}
                </Space>
              ),
            }}
          />
        </>
      ) : null}
    </Space>
  )
}
