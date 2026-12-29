import { useMemo, useState } from 'react'
import { Button, Card, Empty, Input, Popover, Select, Space, Table, Tabs, Tag, Typography } from 'antd'
import { EyeInvisibleOutlined, EyeOutlined } from '@ant-design/icons'
import type { ColumnsType, TablePaginationConfig } from 'antd/es/table'

import type { GlobalDashboardView } from '../types'
import type { CurrencyCode, ExchangeRatesState, MonthlyFinanceCostDetail, MonthlyFinancePaymentInfo, MonthlyFinanceRevenueDetail, MonthlyFinanceSummary } from '../lib/currency'
import { formatMoney } from '../lib/currency'
import { type AgentNetworkSummary, formatBytes, formatSpeed } from '../lib/traffic'
import { readFinanceVisibilityPreference, writeFinanceVisibilityPreference } from '../lib/financeVisibility'
import { listPagination } from '../lib/pagination'
import { useCompactLayout } from '../hooks/useCompactLayout'
import { CompactDataCardList } from './CompactDataCardList'

const { Text } = Typography

const financeTablePagination: TablePaginationConfig = {
  ...listPagination,
  position: ['topRight'],
  showTotal: (total) => `共 ${total} 条`,
}
type FinanceRevenueGroupRow = {
  key: string
  label: string
  detail: string
  clients: string[]
  count: number
  monthlyAmount: number
}

export function OverviewSummaryCard(props: {
  dashboardView: GlobalDashboardView | null
  scopedAgentCount: number
  scopedNodeCount: number
  onlineAgentCount: number
  offlineAgentCount: number
  xuiErrorAgentCount: number
  scopedNetwork: AgentNetworkSummary
  costCurrency: CurrencyCode
  currencyOptions: CurrencyCode[]
  monthlyFinance: MonthlyFinanceSummary
  financeMonth: string
  onFinanceMonthChange?: (month: string) => void
  exchangeRates: ExchangeRatesState
  selectedTag: string
  compact?: boolean
  financePage?: boolean
  restrictedView?: boolean
  onCostCurrencyChange: (currency: CurrencyCode) => void
}) {
  const {
    dashboardView,
    scopedAgentCount,
    scopedNodeCount,
    onlineAgentCount,
    offlineAgentCount,
    xuiErrorAgentCount,
    scopedNetwork,
    costCurrency,
    currencyOptions,
    monthlyFinance,
    financeMonth,
    onFinanceMonthChange,
    exchangeRates,
    selectedTag,
    compact,
    financePage = false,
    restrictedView = false,
    onCostCurrencyChange,
  } = props
  const compactLayout = useCompactLayout() || Boolean(compact)
  const [financeDetailOpen, setFinanceDetailOpen] = useState(financePage)
  const [profitVisible, setProfitVisible] = useState(readFinanceVisibilityPreference)
  const [financeTab, setFinanceTab] = useState('cost')
  const { costRows, revenueRows } = monthlyFinance
  const customerRevenueRows = useMemo(() => buildCustomerRevenueRows(revenueRows), [revenueRows])
  const nodeRevenueRows = useMemo(() => buildNodeRevenueRows(revenueRows), [revenueRows])

  const toggleProfitVisibility = () => {
    setProfitVisible((visible) => {
      const next = !visible
      writeFinanceVisibilityPreference(next)
      return next
    })
  }

  const costColumns: ColumnsType<MonthlyFinanceCostDetail> = [
    {
      title: 'Client VPS',
      dataIndex: 'agentName',
      key: 'agentName',
      width: 220,
      render: (_, record) => (
        <Space direction="vertical" size={2}>
          <Text strong>{record.agentName}</Text>
          <Text type="secondary">{record.agentID}</Text>
          {record.tags.length ? <Space size={[4, 4]} wrap>{record.tags.map((tag) => <Tag key={tag}>{tag}</Tag>)}</Space> : null}
        </Space>
      ),
    },
    {
      title: '原始成本',
      key: 'sourceCost',
      width: 150,
      render: (_, record) => record.amount > 0 ? formatMoney(record.amount, record.currency) : <Tag>未设置</Tag>,
    },
    {
      title: '周期',
      dataIndex: 'cycle',
      key: 'cycle',
      width: 90,
      render: (cycle: MonthlyFinanceCostDetail['cycle']) => cycleLabel(cycle),
    },
    {
      title: '计划缴费日',
      key: 'payment',
      width: 160,
      render: (_, record) => renderPaymentInfo(record.payment),
    },
    {
      title: `折算月成本 (${costCurrency})`,
      key: 'monthlyAmount',
      width: 170,
      align: 'right',
      render: (_, record) => renderMonthlyAmount(record, costCurrency, exchangeRates),
    },
  ]
  const revenueColumns: ColumnsType<MonthlyFinanceRevenueDetail> = [
    {
      title: '客户端',
      key: 'client',
      width: 260,
      render: (_, record) => (
        <Space direction="vertical" size={2}>
          <Text strong>{record.clientLabel}</Text>
          {record.customerName ? <Text type="secondary">{record.customerName}</Text> : null}
          {record.source === 'customer_override' ? <Tag color="gold">用户覆盖价</Tag> : null}
          {record.source === 'customer_total' ? <Tag color="green">Customer 总额</Tag> : null}
          {record.source === 'area_account' ? <Tag color="gold">区域账号收入</Tag> : null}
        </Space>
      ),
    },
    {
      title: '所属 Client VPS',
      key: 'agent',
      width: 180,
      render: (_, record) => (
        <Space direction="vertical" size={0}>
          <Text>{record.agentName}</Text>
          <Text type="secondary">{record.agentID}</Text>
        </Space>
      ),
    },
    {
      title: '入站',
      dataIndex: 'inboundTag',
      key: 'inboundTag',
      width: 140,
      render: (value: string) => value || '-',
    },
    {
      title: '原始收入',
      key: 'sourceRevenue',
      width: 150,
      render: (_, record) => record.amount > 0 ? formatMoney(record.amount, record.currency) : <Tag>未设置</Tag>,
    },
    {
      title: '周期',
      dataIndex: 'cycle',
      key: 'cycle',
      width: 90,
      render: (cycle: MonthlyFinanceRevenueDetail['cycle']) => cycleLabel(cycle),
    },
    {
      title: '服务期（北京时间）',
      key: 'period',
      width: 195,
      render: (_, record) => record.startTime && record.endTime ? (
        <Space direction="vertical" size={0}>
          <Text>{formatFinanceTime(record.startTime)} 起</Text>
          <Text type="secondary">{formatFinanceTime(record.endTime)} 截止</Text>
        </Space>
      ) : <Text type="secondary">按区域收费周期</Text>,
    },
    {
      title: `折算月收入 (${costCurrency})`,
      key: 'monthlyAmount',
      width: 170,
      align: 'right',
      render: (_, record) => renderMonthlyAmount(record, costCurrency, exchangeRates),
    },
  ]
  const revenueGroupColumns: ColumnsType<FinanceRevenueGroupRow> = [
    {
      title: '维度',
      key: 'label',
      width: 260,
      render: (_, record) => (
        <Space direction="vertical" size={2}>
          <Text strong>{record.label}</Text>
          <Text type="secondary">{record.detail}</Text>
        </Space>
      ),
    },
    {
      title: '计费项',
      dataIndex: 'count',
      key: 'count',
      width: 120,
      render: (value: number) => `${value} 项`,
    },
    {
      title: `折算月收入 (${costCurrency})`,
      key: 'monthlyAmount',
      width: 180,
      align: 'right',
      render: (_, record) => formatMoney(record.monthlyAmount, costCurrency),
    },
  ]
  const nodeRevenueColumns: ColumnsType<FinanceRevenueGroupRow> = [
    {
      title: '节点',
      key: 'label',
      width: 260,
      render: (_, record) => (
        <Space direction="vertical" size={2}>
          <Text strong>{record.label}</Text>
          <Text type="secondary">{record.detail}</Text>
        </Space>
      ),
    },
    {
      title: 'Client 信息',
      key: 'clients',
      width: 320,
      render: (_, record) => (
        <Space size={[4, 4]} wrap>
          {record.clients.slice(0, 4).map((client) => <Tag key={client}>{client}</Tag>)}
          {record.clients.length > 4 ? <Tag>+{record.clients.length - 4}</Tag> : null}
        </Space>
      ),
    },
    {
      title: '计费项',
      dataIndex: 'count',
      key: 'count',
      width: 120,
      render: (value: number) => `${value} 项`,
    },
    {
      title: `折算月收入 (${costCurrency})`,
      key: 'monthlyAmount',
      width: 180,
      align: 'right',
      render: (_, record) => formatMoney(record.monthlyAmount, costCurrency),
    },
  ]

  function renderFinanceRows<T>(columns: ColumnsType<T>, dataSource: T[], rowKey: (record: T) => string, loading = false, scrollX = 880) {
    return compactLayout ? (
      <CompactDataCardList columns={columns} dataSource={dataSource} rowKey={(record) => rowKey(record)} />
    ) : (
      <Table size="small" rowKey={(record) => rowKey(record)} columns={columns} dataSource={dataSource} loading={loading} pagination={financeTablePagination} scroll={{ x: scrollX }} />
    )
  }

  return (
    <Card className={`surface-card summary-card${compact ? ' compact-summary-card' : ''}`} bordered={false}>
      {dashboardView ? (
        <>
          {!financePage ? <div className="overview-stat-grid">
            <section className="overview-stat-card overview-stat-blue">
              <div className="overview-stat-title">服务器总数</div>
              <div className="overview-stat-value">
                <span className="overview-stat-dot" />
                <strong>{scopedAgentCount}</strong>
              </div>
              <div className="overview-stat-foot">节点 {scopedNodeCount} · 标签 {dashboardView.totals.tagged_agent_count}</div>
            </section>
            <section className="overview-stat-card overview-stat-green">
              <div className="overview-stat-title">Client 状态</div>
              <div className="overview-network-total">
                <span className="network-down">在线 {onlineAgentCount}</span>
                <span className="network-up">离线 {offlineAgentCount}</span>
              </div>
              <div className="overview-stat-foot">
                {restrictedView ? `仅显示已授权 Client · 链路 ${dashboardView.totals.chain_count}` : `x-ui 异常 ${xuiErrorAgentCount} · 出站 ${dashboardView.totals.outbound_count} · 规则 ${dashboardView.totals.routing_rule_count}`}
              </div>
            </section>
            <section className="overview-stat-card overview-network-card">
              <div className="overview-stat-title">{restrictedView ? '周期已用流量' : '本周期流量'}</div>
              <div className="overview-network-total">
                {restrictedView ? <span className="network-up">{formatBytes(scopedNetwork.used)}</span> : <span className="network-up">↑{formatBytes(scopedNetwork.sent)}</span>}
                {!restrictedView ? <span className="network-down">↓{formatBytes(scopedNetwork.recv)}</span> : null}
              </div>
              {!restrictedView ? <div className="overview-network-speed">
                <span>⬆ {formatSpeed(scopedNetwork.up)}</span>
                <span>⬇ {formatSpeed(scopedNetwork.down)}</span>
              </div> : <div className="overview-stat-foot">不展示总额度，仅展示授权范围内已用总量</div>}
            </section>
            {!restrictedView ? <section
              className="overview-stat-card overview-cost-card overview-cost-card-clickable"
              role="button"
              tabIndex={0}
              aria-expanded={financeDetailOpen}
              title={financeDetailOpen ? '点击收起成本与收入明细' : '点击查看成本与收入明细'}
              onClick={() => setFinanceDetailOpen((open) => !open)}
              onKeyDown={(event) => {
                if (event.key === 'Enter' || event.key === ' ') {
                  event.preventDefault()
                  setFinanceDetailOpen((open) => !open)
                }
              }}
            >
              <div className="overview-stat-title overview-cost-title">
                <span>本月利润</span>
                <Button
                  type="text"
                  size="small"
                  className="overview-profit-visibility"
                  aria-label={profitVisible ? '隐藏利润' : '显示利润'}
                  title={profitVisible ? '隐藏利润' : '显示利润'}
                  icon={profitVisible ? <EyeOutlined /> : <EyeInvisibleOutlined />}
                  onClick={(event) => {
                    event.stopPropagation()
                    toggleProfitVisibility()
                  }}
                  onKeyDown={(event) => event.stopPropagation()}
                />
                <Select
                  className="overview-currency-select"
                  size="small"
                  value={costCurrency}
                  options={currencyOptions.map((currency) => ({ value: currency, label: currency }))}
                  popupMatchSelectWidth={96}
                  onClick={(event) => event.stopPropagation()}
                  onKeyDown={(event) => event.stopPropagation()}
                  onChange={(value) => onCostCurrencyChange(value as CurrencyCode)}
                />
              </div>
              <div className="overview-cost-value">{monthlyFinance.available ? (profitVisible ? formatMoney(monthlyFinance.profitTotal, costCurrency) : '••••••') : '--'}</div>
              <div className="overview-stat-foot">
                {monthlyFinance.available
                  ? `营收 ${formatMoney(monthlyFinance.revenueTotal, costCurrency)} · 花销 ${formatMoney(monthlyFinance.costTotal, costCurrency)}`
                  : monthlyFinance.error || '财务数据加载中'}
              </div>
              {monthlyFinance.missingRateCount > 0 ? (
                <div className="overview-stat-foot">汇率缺失 {monthlyFinance.missingRateCount} 项，合计待补全</div>
              ) : null}
              {monthlyFinance.error && monthlyFinance.available ? <div className="overview-stat-foot">财务账号数据未刷新：{monthlyFinance.error}</div> : null}
              {exchangeRates.error ? <div className="overview-stat-foot">汇率提示：{exchangeRates.error}</div> : null}
            </section> : null}
          </div> : null}
          {!restrictedView && (financeDetailOpen || financePage) ? (
            <div className="finance-detail-panel">
              <div className="finance-detail-head">
                <div>
                  <Text strong>财务月览明细</Text>
                  <Text type="secondary">{financeMonth} · {selectedTag || '全部标签'} · {costCurrency}</Text>
                </div>
                <Space wrap>
                  {onFinanceMonthChange ? <Input key={financeMonth} aria-label="财务月份" type="month" defaultValue={financeMonth}
                    onChange={(event) => {
                      if (/^[0-9]{4}-(0[1-9]|1[0-2])$/.test(event.target.value)) onFinanceMonthChange(event.target.value)
                    }} /> : null}
                  {financePage ? <Select aria-label="财务币种" value={costCurrency}
                    options={currencyOptions.map((currency) => ({ value: currency, label: currency }))}
                    onChange={onCostCurrencyChange} /> : <Button size="small" onClick={() => setFinanceDetailOpen(false)}>收起</Button>}
                </Space>
              </div>
              {monthlyFinance.available ? <>
                <div className="finance-detail-summary">
                  <div>
                    <span>本月服务收入</span>
                    <Button type="link" className="finance-summary-link" onClick={() => setFinanceTab('revenue')}>
                      <strong>{formatMoney(monthlyFinance.revenueTotal, costCurrency)}</strong>
                    </Button>
                  </div>
                  <div>
                    <span>本月固定 VPS 成本</span>
                    <Button type="link" className="finance-summary-link" onClick={() => setFinanceTab('cost')}>
                      <strong>{formatMoney(monthlyFinance.costTotal, costCurrency)}</strong>
                    </Button>
                  </div>
                  <div>
                    <span>本月经营利润</span>
                    <strong className={monthlyFinance.profitTotal >= 0 ? 'finance-positive' : 'finance-negative'}>{formatMoney(monthlyFinance.profitTotal, costCurrency)}</strong>
                  </div>
                </div>
                <Text type="secondary">服务收入 − 固定成本 = 经营利润</Text>
                {monthlyFinance.missingRateCount ? <div><Text type="warning">{monthlyFinance.missingRateCount} 项汇率缺失，当前合计待补全</Text></div> : null}
                {monthlyFinance.error || exchangeRates.error ? <div><Text type="warning">{[monthlyFinance.error, exchangeRates.error].filter(Boolean).join(' · ')}</Text></div> : null}
                <Tabs activeKey={financeTab} onChange={setFinanceTab} items={[
                  { key: 'cost', label: `成本明细 ${costRows.length}`, children: renderFinanceRows(costColumns, costRows, (row) => row.key, false, 880) },
                  { key: 'revenue', label: `收入明细 ${revenueRows.length}`, children: renderFinanceRows(revenueColumns, revenueRows, (row) => row.key, false, 1120) },
                  { key: 'revenue-customer', label: '按用户汇总', children: renderFinanceRows(revenueGroupColumns, customerRevenueRows, (row) => row.key, false, 620) },
                  { key: 'revenue-node', label: '按节点汇总', children: renderFinanceRows(nodeRevenueColumns, nodeRevenueRows, (row) => row.key, false, 880) },
                ]} />
              </> : <Empty description={monthlyFinance.error || '财务数据加载中'} />}
            </div>
          ) : null}
        </>
      ) : (
        <Empty description="暂无全局概览数据" />
      )}
    </Card>
  )
}

function cycleLabel(cycle?: string): string {
  switch (cycle) {
    case 'quarter':
      return '每季'
    case 'semiannual':
      return '每半年'
    case 'year':
      return '每年'
    case 'month':
    default:
      return '每月'
  }
}

function buildCustomerRevenueRows(revenueRows: MonthlyFinanceRevenueDetail[]): FinanceRevenueGroupRow[] {
  const groups = new Map<string, FinanceRevenueGroupRow>()
  for (const row of revenueRows) {
    if (row.monthlyAmount === null) continue
    const key = row.source === 'area_account' ? row.key : String(row.customerID || row.customerName || 'unassigned')
    const group = groups.get(key) || {
      key,
      label: row.customerName || '未分配用户',
      detail: row.source === 'area_account' ? '区域账号收入' : '',
      clients: [], count: 0, monthlyAmount: 0,
    }
    group.count += 1
    group.monthlyAmount += row.monthlyAmount
    groups.set(key, group)
  }
  return [...groups.values()].sort((left, right) => right.monthlyAmount - left.monthlyAmount)
}

function buildNodeRevenueRows(revenueRows: MonthlyFinanceRevenueDetail[]): FinanceRevenueGroupRow[] {
  const groups = new Map<string, FinanceRevenueGroupRow>()
  for (const row of revenueRows) {
    const amount = row.monthlyAmount || 0
    if (amount <= 0) {
      continue
    }
    const nodeLabel = row.nodeLabel || row.inboundTag || (row.inboundID ? `Inbound #${row.inboundID}` : '未指定入站')
    const nodeDetail = [row.inboundTag || (row.inboundID ? `Inbound #${row.inboundID}` : ''), row.agentName].filter(Boolean).join(' · ')
    const clientLabel = row.clientLabel
    const key = `${row.agentID}\u0000${row.inboundID}\u0000${row.inboundTag}`
    const current = groups.get(key) || {
      key,
      label: nodeLabel,
      detail: nodeDetail,
      clients: [],
      count: 0,
      monthlyAmount: 0,
    }
    current.count += 1
    current.monthlyAmount += amount
    if (clientLabel && !current.clients.includes(clientLabel)) {
      current.clients.push(clientLabel)
    }
    groups.set(key, current)
  }
  return [...groups.values()].sort((left, right) => right.monthlyAmount - left.monthlyAmount)
}

const serviceTimestamp = new Intl.DateTimeFormat('sv-SE', {
  timeZone: 'Asia/Shanghai', year: 'numeric', month: '2-digit', day: '2-digit',
  hour: '2-digit', minute: '2-digit', second: '2-digit', hourCycle: 'h23',
})

function formatFinanceTime(value: number): string {
  return serviceTimestamp.format(value).replace(/:00$/, '')
}

function renderMonthlyAmount(row: MonthlyFinanceCostDetail | MonthlyFinanceRevenueDetail, currency: CurrencyCode, exchangeRates: ExchangeRatesState) {
  const { calculation } = row
  const { cycleMonths, rate, serviceDays, periodDays, sourceMonthlyAmount, roundingAdjustment } = calculation
  const number = (value: number) => value.toLocaleString('zh-CN', { maximumFractionDigits: 8, useGrouping: false })
  const fraction = serviceDays !== undefined && periodDays !== undefined
    ? `× ${number(serviceDays)} 天 ÷ ${number(periodDays)} 天`
    : `÷ ${cycleMonths} 个月`
  return <Popover trigger="click" title="金额怎么算" content={<Space direction="vertical" size={4}>
    {'priceCycle' in row && row.priceCycle && row.priceAmount !== undefined ? (
      <Text type="secondary">覆盖价 {formatMoney(row.priceAmount, row.currency)} / {cycleLabel(row.priceCycle)}，折成本期 {formatMoney(row.amount, row.currency)}</Text>
    ) : null}
    {'calculatedFrom' in row && row.calculatedFrom !== undefined && row.calculatedUntil !== undefined ? (
      <Text type="secondary">本月覆盖 {formatFinanceTime(row.calculatedFrom)} 至 {formatFinanceTime(row.calculatedUntil)}（截止）</Text>
    ) : null}
    <Text>{formatMoney(row.amount, row.currency)} {fraction} = {formatMoney(sourceMonthlyAmount, row.currency)}{roundingAdjustment ? '（含分摊尾差）' : ''}</Text>
    {row.currency !== currency && (rate === null ? <Text type="warning">当前缺少 {row.currency} → {currency} 汇率</Text> : <>
      <Text>{row.currency} → {currency} × {number(rate)} = {formatMoney(row.monthlyAmount ?? 0, currency)}</Text>
      {exchangeRates.date || exchangeRates.error ? <Text type="secondary">{[exchangeRates.date, exchangeRates.error].filter(Boolean).join(' · ')}</Text> : null}
    </>)}
  </Space>}>
    <Button type="link" size="small" className="finance-summary-link">{row.monthlyAmount === null ? '汇率缺失' : formatMoney(row.monthlyAmount, currency)}</Button>
  </Popover>
}

function renderPaymentInfo(payment: MonthlyFinancePaymentInfo | null) {
  if (!payment) {
    return <Tag>未设置日期</Tag>
  }
  const color = payment.status === 'paid' ? 'default' : payment.status === 'today' ? 'processing' : 'warning'
  const label = payment.status === 'paid' ? '本期已过' : payment.status === 'today' ? '今日' : '待到日期'
  return (
    <Space direction="vertical" size={2}>
      <Text>{payment.date}</Text>
      <Tag color={color}>{label}</Tag>
    </Space>
  )
}
