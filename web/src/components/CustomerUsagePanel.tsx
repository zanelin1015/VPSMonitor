import { Fragment, useEffect, useMemo, useState } from 'react'
import { Button, Card, Empty, Pagination, Segmented, Space, Spin, Typography } from 'antd'
import { BarChartOutlined, DownOutlined, RightOutlined, UnorderedListOutlined } from '@ant-design/icons'

import type { CustomerDailyLinkUsage, CustomerDailyUsage, CustomerOverviewResponse, CustomerUsageResponse } from '../types'
import { customerLinkDisplayName, customerUsageFallback, formatCustomerTrafficRecordTime } from '../lib/customerPresentation'
import { listPagination, DEFAULT_PAGE_SIZE } from '../lib/pagination'
import { formatBytes } from '../lib/traffic'
import { useListPagination } from '../hooks/useListPagination'

const { Text, Title } = Typography

export function CustomerUsagePanel(props: {
  overview: CustomerOverviewResponse | null
  usage: CustomerUsageResponse | null
  range: '7d' | '30d'
  dateFrom: string
  dateTo: string
  loading: boolean
  onRangeChange: (range: '7d' | '30d') => void
  onDateRangeChange: (from: string, to: string) => void
}) {
  const [historyView, setHistoryView] = useState<'chart' | 'list'>('chart')
  const [expandedDailyDates, setExpandedDailyDates] = useState<string[]>([])
  const [customDateFrom, setCustomDateFrom] = useState(props.dateFrom)
  const [customDateTo, setCustomDateTo] = useState(props.dateTo)
  const fallback = customerUsageFallback(props.overview)
  const summary = props.usage || fallback
  const daily = props.usage?.daily || []
  const records = props.usage?.records || []
  const history = records.length ? records : [...daily].reverse()
  const linksByAssignmentID = useMemo(() => new Map((props.overview?.links || []).map((link) => [link.assignment_id, link])), [props.overview?.links])
  const dailyPages = useListPagination(daily.length, props.usage)
  const historyPages = useListPagination(history.length, props.usage)
  const visibleDaily = daily.slice((dailyPages.page - 1) * dailyPages.pageSize, dailyPages.page * dailyPages.pageSize)
  const visibleHistory = history.slice((historyPages.page - 1) * historyPages.pageSize, historyPages.page * historyPages.pageSize)

  useEffect(() => {
    setCustomDateFrom(props.dateFrom)
    setCustomDateTo(props.dateTo)
  }, [props.dateFrom, props.dateTo])

  useEffect(() => {
    setExpandedDailyDates([])
  }, [props.usage])

  const toggleDailyDate = (date: string) => {
    setExpandedDailyDates((current) => current.includes(date) ? current.filter((value) => value !== date) : [...current, date])
  }

  return (
    <Card bordered={false} className="surface-card customer-usage-panel">
      <div className="customer-usage-header">
        <div>
          <Title level={3}>流量用量</Title>
          <Text type="secondary">上传、下载和每日消耗，按当前授权链路汇总</Text>
        </div>
        <Space wrap>
          <Segmented
            value={props.range}
            options={[{ label: '近 7 天', value: '7d' }, { label: '近 30 天', value: '30d' }]}
            onChange={(value) => props.onRangeChange(value as '7d' | '30d')}
          />
          <Segmented
            value={historyView}
            aria-label="历史记录查看方式"
            options={[
              { label: <span><BarChartOutlined /> 每日用量</span>, value: 'chart' },
              { label: <span><UnorderedListOutlined /> 最近记录</span>, value: 'list' },
            ]}
            onChange={(value) => setHistoryView(value as 'chart' | 'list')}
          />
          <Space size={6} className="customer-usage-date-filter">
            <input aria-label="开始日期" type="date" value={customDateFrom} onChange={(event) => setCustomDateFrom(event.target.value)} />
            <span aria-hidden="true">至</span>
            <input aria-label="结束日期" type="date" value={customDateTo} onChange={(event) => setCustomDateTo(event.target.value)} />
            <Button
              size="small"
              type="primary"
              disabled={!customDateFrom || !customDateTo || customDateFrom > customDateTo}
              onClick={() => props.onDateRangeChange(customDateFrom, customDateTo)}
            >
              查询
            </Button>
          </Space>
        </Space>
      </div>

      <Spin spinning={props.loading}>
        <div className="customer-usage-summary-grid">
          <div className="customer-usage-summary-item customer-usage-summary-primary">
            <Text type="secondary">本周期已用</Text>
            <strong>{formatBytes(summary.counted_total_bytes)}</strong>
          </div>
          <div className="customer-usage-summary-item">
            <Text type="secondary">上传</Text>
            <strong>{formatBytes(summary.upload_bytes)}</strong>
          </div>
          <div className="customer-usage-summary-item">
            <Text type="secondary">下载</Text>
            <strong>{formatBytes(summary.download_bytes)}</strong>
          </div>
          <div className="customer-usage-summary-item">
            <Text type="secondary">可用总流量</Text>
            <strong>{summary.unlimited ? '无限量' : formatBytes(summary.quota_bytes)}</strong>
          </div>
        </div>

        {historyView === 'chart' ? (
          <>
            {daily.length ? (
              <div className="customer-usage-daily-list">
                <div className="customer-usage-table-wrap" role="region" aria-label="每日流量表" tabIndex={0}>
                  <table className="customer-usage-table">
                    <thead><tr><th>每日用量</th><th>上传</th><th>下载</th><th>合计</th><th>计费用量</th></tr></thead>
                    <tbody>{visibleDaily.map((item: CustomerDailyUsage) => {
                      const linkUsage = item.links || []
                      const expanded = expandedDailyDates.includes(item.date)
                      return (
                        <Fragment key={`daily-${item.date}`}>
                          <tr className={linkUsage.length ? 'customer-usage-daily-row customer-usage-daily-row-expandable' : 'customer-usage-daily-row'}>
                            <td>
                              {linkUsage.length ? (
                                <button
                                  type="button"
                                  className="customer-usage-expand-button"
                                  aria-label={`${expanded ? '收起' : '展开'} ${item.date} 的链路用量`}
                                  aria-expanded={expanded}
                                  onClick={() => toggleDailyDate(item.date)}
                                >
                                  {expanded ? <DownOutlined /> : <RightOutlined />}
                                  <span>{item.date}</span>
                                </button>
                              ) : item.date}
                            </td>
                            <td>{formatBytes(item.upload_bytes)}</td>
                            <td>{formatBytes(item.download_bytes)}</td>
                            <td>{formatBytes(item.total_bytes)}</td>
                            <td>{formatBytes(item.counted_bytes)}</td>
                          </tr>
                          {expanded ? (
                            <tr key={`detail-${item.date}-links`} className="customer-usage-daily-details-row">
                              <td colSpan={5}>
                                <div className="customer-usage-daily-details" aria-label={`${item.date} 链路用量明细`}>
                                  <div className="customer-usage-daily-details-title">链路用量明细</div>
                                  <div className="customer-usage-daily-details-head">
                                    <span>链路</span><span>上传</span><span>下载</span><span>合计</span><span>计费用量</span>
                                  </div>
                                  {linkUsage.map((linkItem: CustomerDailyLinkUsage) => {
                                    const link = linksByAssignmentID.get(linkItem.assignment_id)
                                    return (
                                      <div key={`${item.date}-${linkItem.assignment_id}`} className="customer-usage-daily-details-item">
                                        <span className="customer-usage-daily-details-name">{link ? customerLinkDisplayName(link) : `链路 #${linkItem.assignment_id}`}</span>
                                        <span>{formatBytes(linkItem.upload_bytes)}</span>
                                        <span>{formatBytes(linkItem.download_bytes)}</span>
                                        <span>{formatBytes(linkItem.total_bytes)}</span>
                                        <span>{formatBytes(linkItem.counted_bytes)}</span>
                                      </div>
                                    )
                                  })}
                                </div>
                              </td>
                            </tr>
                          ) : null}
                        </Fragment>
                      )
                    })}</tbody>
                  </table>
                </div>
                {daily.length > DEFAULT_PAGE_SIZE ? (
                  <Pagination
                    {...listPagination}
                    className="customer-usage-pagination"
                    current={dailyPages.page}
                    pageSize={dailyPages.pageSize}
                    total={daily.length}
                    size="small"
                    onChange={dailyPages.onChange}
                  />
                ) : null}
              </div>
            ) : null}
          </>
        ) : (
          <div className="customer-usage-history-list" aria-label="最近流量记录">
            <div className="customer-usage-chart-head">
              <Text strong>最近流量记录</Text>
              <Text type="secondary">仅保留最近 3 天 · 上传 / 下载</Text>
            </div>
            {history.length ? visibleHistory.map((item) => {
              const isRecord = 'recorded_at' in item
              const date = isRecord ? item.recorded_at : item.date
              const label = isRecord ? formatCustomerTrafficRecordTime(date) : date
              return (
                <div key={`history-${date}`} className="customer-usage-history-row">
                  <Text className="customer-usage-history-date">{label}</Text>
                  <div className="customer-usage-history-values">
                    <span className="customer-usage-history-upload">↑ {formatBytes(item.upload_bytes)}</span>
                    <span className="customer-usage-history-download">↓ {formatBytes(item.download_bytes)}</span>
                  </div>
                </div>
              )
            }) : (
              <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="暂无流量历史记录，等待下一次采集" />
            )}
            {history.length > DEFAULT_PAGE_SIZE ? (
              <Pagination
                {...listPagination}
                className="customer-usage-pagination"
                current={historyPages.page}
                pageSize={historyPages.pageSize}
                total={history.length}
                size="small"
                onChange={historyPages.onChange}
              />
            ) : null}
          </div>
        )}
      </Spin>
    </Card>
  )
}
