import { useEffect, useMemo, useState } from 'react'
import { Alert, Button, Card, Empty, Input, Segmented, Space, Table, Typography } from 'antd'
import { ReloadOutlined } from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import { fetchJSON } from '../lib/api'
import { listPagination } from '../lib/pagination'
import { PingHistoryChart, type PingHistoryMetric, type PingPoint } from './PingHistoryChart'

const { Text } = Typography
const minuteMS = 60_000
const carrierNames = { telecom: '电信', unicom: '联通', mobile: '移动' }
const sampleTime = new Intl.DateTimeFormat('zh-CN', { timeZone: 'Asia/Shanghai', dateStyle: 'short', timeStyle: 'medium' })
const ranges = [{ label: '近 1 小时', value: '1h' }, { label: '近 24 小时', value: '24h' }, { label: '近 7 天', value: '7d' }, { label: '按日期', value: 'date' }] as const
type Range = typeof ranges[number]['value']

interface PingResult {
  carrier: keyof typeof carrierNames
  city?: string
  source_asn?: number
  target?: string
  stats?: { average_ms?: number; loss: number }
  error?: string
}

interface PingHistory {
  target: string
  ix_relay: boolean
  from: string
  to: string
  samples: { collected_at: string; target: string; results: PingResult[] }[]
}

interface PingRow extends PingResult {
  collectedAt: string
  sampleTarget: string
}

const columns: ColumnsType<PingRow> = [
  { title: '采样时间（北京时间）', dataIndex: 'collectedAt', width: 182, render: (value: string) => sampleTime.format(new Date(value)) },
  { title: '探针', key: 'probe', width: 180, render: (_, row) => <>{row.city ? row.city + ' · ' : ''}{carrierNames[row.carrier]}{row.source_asn ? <Text type="secondary"> · AS{row.source_asn}</Text> : null}</> },
  { title: '目标', key: 'target', width: 180, render: (_, row) => <>{row.sampleTarget}{row.target && row.target !== row.sampleTarget ? <div><Text type="secondary">{row.target}</Text></div> : null}</> },
  { title: '平均延迟', key: 'rtt', width: 105, render: (_, row) => row.stats?.average_ms == null ? '—' : row.stats.average_ms.toFixed(1) + ' ms' },
  { title: '丢包率', key: 'loss', width: 95, render: (_, row) => row.stats == null ? '—' : row.stats.loss.toFixed(0) + '%' },
  { title: '状态', key: 'status', render: (_, row) => row.error || (row.stats?.loss === 100 ? '目标未响应' : '完成') },
]

function beijingToday() {
  return new Intl.DateTimeFormat('sv-SE', { timeZone: 'Asia/Shanghai', year: 'numeric', month: '2-digit', day: '2-digit' }).format(new Date())
}

export function AgentPingMonitorPanel({ agentID, active }: { agentID: string; active: boolean }) {
  const endpoint = '/api/v1/agents/' + encodeURIComponent(agentID) + '/ping-monitor'
  const [range, setRange] = useState<Range>('24h')
  const [date, setDate] = useState(beijingToday)
  const [metric, setMetric] = useState<PingHistoryMetric>('latency')
  const [view, setView] = useState<PingHistory>()
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [refresh, setRefresh] = useState(0)

  useEffect(() => {
    if (!active) return
    const controller = new AbortController()
    let timer: ReturnType<typeof setTimeout> | undefined
    setLoading(true)
    setError('')

    async function load() {
      try {
        const query = range === 'date' ? 'date=' + encodeURIComponent(date) : 'range=' + range
        const result = await fetchJSON<PingHistory>(endpoint + '?' + query, { signal: controller.signal })
        if (controller.signal.aborted) return
        setView(result)
        setError('')
      } catch (err) {
        if (!controller.signal.aborted) setError(err instanceof Error ? err.message : '读取 Ping 历史失败')
      } finally {
        if (!controller.signal.aborted) {
          setLoading(false)
          if (range !== 'date' || date === beijingToday()) timer = setTimeout(load, minuteMS)
        }
      }
    }

    void load()
    return () => {
      controller.abort()
      clearTimeout(timer)
    }
  }, [active, date, endpoint, range, refresh])

  const { series, rows } = useMemo(() => {
    const seriesByName = new Map<string, PingPoint[]>()
    const rows: PingRow[] = []
    for (const sample of view?.samples ?? []) {
      const time = Math.floor(Date.parse(sample.collected_at) / minuteMS) * minuteMS
      for (const result of sample.results) {
        rows.push({ ...result, collectedAt: sample.collected_at, sampleTarget: sample.target })
        if (!result.city) continue
        const name = result.city + ' · ' + carrierNames[result.carrier]
        const points = seriesByName.get(name) ?? []
        if (!seriesByName.has(name)) seriesByName.set(name, points)
        points.push({ time, latency: result.stats?.average_ms ?? null, loss: result.stats?.loss ?? null })
      }
    }
    rows.reverse()
    return { series: Array.from(seriesByName, ([name, points]) => ({ name, points })), rows }
  }, [view?.samples])

  return <Card bordered={false} title="去程 Ping 历史" extra={<Button icon={<ReloadOutlined />} loading={loading} onClick={() => setRefresh(version => version + 1)}>刷新</Button>}>
    <Space direction="vertical" size="middle" style={{ width: '100%' }}>
      {view && (view.ix_relay
        ? <Alert showIcon type="info" message="IX 中转 Client 已跳过公网拨测" />
        : view.target
          ? <Space wrap><Text type="secondary">自动拨测 IP</Text><Text code>{view.target}</Text><Text type="secondary">每分钟采集</Text></Space>
          : <Text type="secondary">等待 Client 上报有效的公网 IP</Text>)}
      {error && <Alert showIcon type="error" message={error} />}
      <Space wrap>
        <Segmented<Range> aria-label="历史范围" options={ranges.map(option => ({ ...option }))} value={range} onChange={setRange} />
        {range === 'date' && <Input aria-label="历史日期（北京时间）" type="date" value={date} max={beijingToday()} onChange={event => { if (event.target.value) setDate(event.target.value) }} />}
        <Segmented<PingHistoryMetric> aria-label="图表指标" options={[{ label: '平均延迟', value: 'latency' }, { label: '丢包率', value: 'loss' }]} value={metric} onChange={setMetric} />
      </Space>
      {view && series.length > 0 ? <PingHistoryChart series={series} metric={metric} from={Date.parse(view.from)} to={Date.parse(view.to)} /> :
        !loading && <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="这个时间段暂无可绘制数据" />}
      <Table columns={columns} dataSource={rows} loading={loading && !view} pagination={listPagination} size="small" scroll={{ x: 880 }}
        rowKey={row => row.collectedAt + '/' + row.carrier} locale={{ emptyText: '暂无拨测记录' }} />
    </Space>
  </Card>
}
