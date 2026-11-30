import { useState } from 'react'
import { Alert, Button, Card, Input, Segmented, Space, Typography } from 'antd'
import { ReloadOutlined } from '@ant-design/icons'
import { useAgentTrafficUsage } from '../hooks/useAgentTrafficUsage'
import type { NetworkInterfaceTrafficMode } from '../lib/networkInterfaceTraffic'
import type { NetworkInterfaceTrafficResponse, RealmTrafficUsageResponse } from '../types'
import { NetworkInterfaceTrafficPanel } from './NetworkInterfaceTrafficPanel'
import { RealmTrafficPanel } from './RealmTrafficPanel'

const { Text } = Typography
const dayMs = 86_400_000
const beijingDate = new Intl.DateTimeFormat('sv-SE', { timeZone: 'Asia/Shanghai', year: 'numeric', month: '2-digit', day: '2-digit' })
type Source = 'interfaces' | 'realm'

export function AgentTrafficMonitorPanel({ agentID, canViewInterfaces, canViewRealm }: { agentID: string; canViewInterfaces: boolean; canViewRealm: boolean }) {
  const today = beijingDate.format()
  const [range, setRange] = useState(() => ({ from: beijingDate.format(Date.now() - 6 * dayMs), to: today }))
  const [draft, setDraft] = useState(range)
  const [rangeError, setRangeError] = useState('')
  const [preferredSource, setPreferredSource] = useState<Source>('interfaces')
  const [interfaceKey, setInterfaceKey] = useState<string>()
  const [mode, setMode] = useState<NetworkInterfaceTrafficMode>('both')
  const hasSourceChoice = canViewInterfaces && canViewRealm
  const source = hasSourceChoice ? preferredSource : canViewInterfaces ? 'interfaces' : 'realm'
  const { data, error, loading, refresh } = useAgentTrafficUsage<NetworkInterfaceTrafficResponse | RealmTrafficUsageResponse>(agentID, source === 'interfaces' ? 'interfaces/traffic' : 'realm/traffic', range.from, range.to)
  const realmData = data && 'enabled' in data ? data : undefined
  const interfaceData = data && !('enabled' in data) ? data : undefined

  function applyRange(next: { from: string; to: string }) {
    const days = (Date.parse(next.to) - Date.parse(next.from)) / dayMs
    if (!Number.isFinite(days) || days < 0 || days > 365) {
      setRangeError('请选择有效的起止日期，单次最多查询 366 天')
      return
    }
    setRangeError('')
    setDraft(next)
    if (next.from === range.from && next.to === range.to) refresh()
    setRange(next)
  }

  return <Card bordered={false} title="流量监控" extra={<Button icon={<ReloadOutlined />} loading={loading} onClick={refresh}>刷新</Button>}>
    <Space direction="vertical" size="middle" style={{ width: '100%' }}>
      {hasSourceChoice && <Segmented<Source> aria-label="流量统计来源" value={source} onChange={setPreferredSource} options={[
        { label: '网卡', value: 'interfaces' },
        { label: 'Realm 端口', value: 'realm' },
      ]} />}
      <Space wrap>
        <Input aria-label="流量开始日期" type="date" value={draft.from} style={{ width: 160 }} onChange={event => setDraft(current => ({ ...current, from: event.target.value }))} />
        <Text>至</Text>
        <Input aria-label="流量结束日期" type="date" value={draft.to} style={{ width: 160 }} onChange={event => setDraft(current => ({ ...current, to: event.target.value }))} />
        <Button type="primary" onClick={() => applyRange(draft)}>查询</Button>
        <Button onClick={() => applyRange({ from: today, to: today })}>今日</Button>
        <Button onClick={() => applyRange({ from: beijingDate.format(Date.now() - 6 * dayMs), to: today })}>近 7 天</Button>
        <Button onClick={() => applyRange({ from: `${today.slice(0, 7)}-01`, to: today })}>本月</Button>
      </Space>
      {(rangeError || error) && <Alert showIcon type="error" message={rangeError || error} />}
      {data && <Text type="secondary">统计周期 {data.from} 至 {data.to}（北京时间）</Text>}
      {source === 'interfaces' ? <NetworkInterfaceTrafficPanel
        data={interfaceData}
        loading={loading}
        interfaceKey={interfaceKey}
        onInterfaceChange={setInterfaceKey}
        mode={mode}
        onModeChange={setMode}
      /> : <RealmTrafficPanel data={realmData} loading={loading} />}
    </Space>
  </Card>
}
