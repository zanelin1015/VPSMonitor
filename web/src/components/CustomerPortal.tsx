import { useEffect, useMemo, useRef, useState } from 'react'
import { Alert, App as AntdApp, Button, Card, Empty, Input, Modal, Progress, QRCode, Space, Spin, Statistic, Tag, Typography } from 'antd'
import { BarChartOutlined, CheckOutlined, CloseOutlined, CopyOutlined, DashboardOutlined, EditOutlined, LinkOutlined, LockOutlined, LogoutOutlined, ReloadOutlined } from '@ant-design/icons'

import type { CustomerAuthResponse, CustomerLinkEntrance, CustomerLinkView, CustomerOverviewResponse, CustomerSubscriptionURLResponse, CustomerUsageResponse, CustomerUser } from '../types'
import { fetchJSON, formatDateTime } from '../lib/appHelpers'
import { CountryFlag } from './CountryFlag'
import { CUSTOMER_SESSION_EXPIRED_EVENT } from '../lib/api'
import { LoginScreen } from './LoginScreen'
import { CustomerSupportWidget } from './CustomerSupportWidget'
import { CustomerThemeButton } from './CustomerThemeButton'
import { CustomerAnnouncementBar, CustomerAnnouncementModal } from './CustomerAnnouncements'
import { CustomerLinkTraffic, CustomerTopologyMap } from './CustomerLinkDetails'
import { CustomerSubscriptionModal } from './CustomerSubscriptionModal'
import { CustomerUsagePanel } from './CustomerUsagePanel'
import { readNodeImportTarget, saveNodeImportTarget } from '../lib/nodeImport'
import { NodeImportTargetSelector } from './NodeImportTargetSelector'
import { routeTypeLabels } from '../lib/agentClassification'

import {
  customerAnnouncementReadKey,
  customerLinkDisplayName,
  customerLinkImportURL,
  customerLinkMetaItems,
  customerLinkSummaryText,
} from '../lib/customerPresentation'

const { Text, Title } = Typography

export function CustomerPortal() {
  const { message } = AntdApp.useApp()
  const [sessionLoading, setSessionLoading] = useState(true)
  const [loginLoading, setLoginLoading] = useState(false)
  const [overviewLoading, setOverviewLoading] = useState(false)
  const [usageLoading, setUsageLoading] = useState(false)
  const [usageRange, setUsageRange] = useState<'7d' | '30d'>('30d')
  const [usageFrom, setUsageFrom] = useState('')
  const [usageTo, setUsageTo] = useState('')
  const [usage, setUsage] = useState<CustomerUsageResponse | null>(null)
  const [activeMenu, setActiveMenu] = useState<'overview' | 'usage' | 'links'>('overview')
  const [savingRemarkID, setSavingRemarkID] = useState<number | null>(null)
  const [passwordModalOpen, setPasswordModalOpen] = useState(false)
  const [passwordSaving, setPasswordSaving] = useState(false)
  const [subscriptionModalOpen, setSubscriptionModalOpen] = useState(false)
  const [subscriptionRefreshing, setSubscriptionRefreshing] = useState(false)
  const [passwordForm, setPasswordForm] = useState({
    current_password: '',
    new_password: '',
    confirm_password: '',
  })
  const [qrTarget, setQrTarget] = useState<{ link: CustomerLinkView; name?: string } | null>(null)
  const [announcementModalOpen, setAnnouncementModalOpen] = useState(false)
  const [announcementIndex, setAnnouncementIndex] = useState(0)
  const [readAnnouncementIDs, setReadAnnouncementIDs] = useState<string[]>([])
  const [editingRemarkID, setEditingRemarkID] = useState<number | null>(null)
  const [user, setUser] = useState<CustomerUser | null>(null)
  const [overview, setOverview] = useState<CustomerOverviewResponse | null>(null)
  const [loginForm, setLoginForm] = useState({ username: '', password: '' })
  const [remarkDrafts, setRemarkDrafts] = useState<Record<number, string>>({})
  const subscriptionURL = overview?.clash_subscription_url || overview?.mihomo_subscription_url || ''
  const qrLink = qrTarget?.link
  const qrName = qrTarget?.name ?? (qrLink ? remarkDrafts[qrLink.assignment_id] : undefined)
  const [nodeImportTarget, setNodeImportTarget] = useState(readNodeImportTarget)
  const lastAnnouncementSetRef = useRef('')

  useEffect(() => {
    saveNodeImportTarget(nodeImportTarget)
  }, [nodeImportTarget])

  useEffect(() => {
    const username = user?.username || ''
    if (!username) {
      setReadAnnouncementIDs([])
      return
    }
    try {
      const stored = window.localStorage.getItem(customerAnnouncementReadKey(username))
      const parsed = stored ? JSON.parse(stored) : []
      setReadAnnouncementIDs(Array.isArray(parsed) ? parsed.filter((value): value is string => typeof value === 'string') : [])
    } catch {
      setReadAnnouncementIDs([])
    }
  }, [user?.username])

  useEffect(() => {
    const serverReadIDs = overview?.read_announcement_ids || []
    if (serverReadIDs.length) {
      setReadAnnouncementIDs((current) => Array.from(new Set([...current, ...serverReadIDs])))
    }
  }, [overview?.read_announcement_ids])

  useEffect(() => {
    document.title = 'ZaneLin Customer'
    return () => {
      document.title = 'ZaneLin'
    }
  }, [])

  useEffect(() => {
    const onSessionExpired = () => {
      setUser(null)
      setOverview(null)
      setUsage(null)
      setPasswordModalOpen(false)
      setSubscriptionModalOpen(false)
      setQrTarget(null)
      setAnnouncementModalOpen(false)
      setRemarkDrafts({})
    }
    window.addEventListener(CUSTOMER_SESSION_EXPIRED_EVENT, onSessionExpired)
    return () => window.removeEventListener(CUSTOMER_SESSION_EXPIRED_EVENT, onSessionExpired)
  }, [])

  useEffect(() => {
    void loadSession()
  }, [])

  function openCustomerSection(next: 'overview' | 'usage' | 'links') {
    setActiveMenu(next)
    if (next === 'usage' && !usage && !usageLoading) {
      void loadUsage('30d')
    }
  }

  useEffect(() => {
    const announcements = overview?.announcements || []
    const setKey = JSON.stringify(announcements.map((item) => [item.id, item.level, item.title, item.content, item.link_label, item.link_url]))
    if (announcements.length === 0) {
      setAnnouncementModalOpen(false)
      lastAnnouncementSetRef.current = ''
      return
    }
    // The server response is already available in this render; the effect
    // that copies its read IDs into local state runs after this render.
    const readIDs = new Set([...readAnnouncementIDs, ...(overview?.read_announcement_ids || [])])
    const firstUnreadIndex = announcements.findIndex((item) => !readIDs.has(item.id))
    if (firstUnreadIndex >= 0 && setKey !== lastAnnouncementSetRef.current) {
      lastAnnouncementSetRef.current = setKey
      setAnnouncementIndex(firstUnreadIndex)
      setAnnouncementModalOpen(true)
    }
  }, [overview?.announcements, overview?.read_announcement_ids, readAnnouncementIDs])

  const exitCountryCount = useMemo(() => {
    const values = new Set<string>()
    for (const link of overview?.links || []) {
      const country = link.exit_country_code || link.exit_country_name
      if (country) {
        values.add(country)
      }
    }
    return values.size
  }, [overview?.links])

  async function loadSession() {
    setSessionLoading(true)
    try {
      const data = await fetchJSON<CustomerAuthResponse>('/api/v1/customer/session')
      setUser(data.user)
      // The overview is the first screen customers need. Loading usage here
      // kept the entire portal behind a spinner while a potentially large
      // traffic query was running; usage is loaded when its section is opened.
      void loadOverview()
    } catch {
      setUser(null)
      setOverview(null)
    } finally {
      setSessionLoading(false)
    }
  }

  async function login() {
    setLoginLoading(true)
    try {
      const data = await fetchJSON<CustomerAuthResponse>('/api/v1/customer/login', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(loginForm),
      })
      setUser(data.user)
      setLoginForm({ username: data.user.username, password: '' })
      void loadOverview()
      message.success('登录成功')
    } catch (error) {
      message.error(error instanceof Error ? error.message : '登录失败')
    } finally {
      setLoginLoading(false)
    }
  }

  async function logout() {
    try {
      await fetchJSON<{ status: string }>('/api/v1/customer/logout', { method: 'POST' })
    } catch {
      // Local state is cleared even if the cookie cleanup request fails.
    }
    setUser(null)
    setOverview(null)
    setUsage(null)
    setActiveMenu('overview')
    setRemarkDrafts({})
    setAnnouncementModalOpen(false)
    setAnnouncementIndex(0)
    lastAnnouncementSetRef.current = ''
  }

  function confirmAnnouncementsRead() {
    const announcements = overview?.announcements || []
    const username = user?.username || ''
    const ids = announcements.map((item) => item.id).filter(Boolean)
    if (username && ids.length) {
      const next = Array.from(new Set([...readAnnouncementIDs, ...ids]))
      setReadAnnouncementIDs(next)
      try {
        window.localStorage.setItem(customerAnnouncementReadKey(username), JSON.stringify(next))
      } catch {
        // Remembering read state is optional; the current session still closes.
      }
      void fetchJSON('/api/v1/customer/announcements/read', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ announcement_ids: ids }),
      }).catch(() => {
        // Keep the local state when the server acknowledgement is temporarily unavailable.
      })
    }
    setAnnouncementModalOpen(false)
  }

  async function loadOverview() {
    setOverviewLoading(true)
    try {
      const data = await fetchJSON<CustomerOverviewResponse>('/api/v1/customer/overview')
      setOverview(data)
      setRemarkDrafts(Object.fromEntries(data.links.map((link) => [link.assignment_id, link.remark || ''])))
    } catch (error) {
      if (error instanceof Error) {
        message.error(error.message)
      }
    } finally {
      setOverviewLoading(false)
    }
  }

  async function loadUsage(range: '7d' | '30d' = usageRange, from = usageFrom, to = usageTo) {
    setUsageLoading(true)
    try {
      const query = from && to ? `from=${encodeURIComponent(from)}&to=${encodeURIComponent(to)}` : `range=${range}`
      const data = await fetchJSON<CustomerUsageResponse>(`/api/v1/customer/usage?${query}`)
      setUsage(data)
    } catch (error) {
      if (error instanceof Error) {
        message.error(error.message)
      }
    } finally {
      setUsageLoading(false)
    }
  }

  async function refreshCustomerData() {
    const tasks = [loadOverview()]
    if (usage || activeMenu === 'usage') {
      tasks.push(loadUsage(usageRange))
    }
    await Promise.all(tasks)
  }

  async function saveRemark(link: CustomerLinkView) {
    setSavingRemarkID(link.assignment_id)
    try {
      const remark = remarkDrafts[link.assignment_id] || ''
      await fetchJSON(`/api/v1/customer/assignments/${link.assignment_id}/remark`, {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ remark }),
      })
      setOverview((current) => current ? {
        ...current,
        links: current.links.map((item) => item.assignment_id === link.assignment_id ? { ...item, remark } : item),
      } : current)
      setEditingRemarkID(null)
      message.success('备注已保存')
    } catch (error) {
      message.error(error instanceof Error ? error.message : '保存备注失败')
    } finally {
      setSavingRemarkID(null)
    }
  }

  function openPasswordModal() {
    setPasswordForm({
      current_password: '',
      new_password: '',
      confirm_password: '',
    })
    setPasswordModalOpen(true)
  }

  async function saveCustomerPassword() {
    if (!passwordForm.current_password || !passwordForm.new_password) {
      message.warning('请填写当前密码和新密码')
      return
    }
    if (passwordForm.new_password !== passwordForm.confirm_password) {
      message.error('两次输入的新密码不一致')
      return
    }
    setPasswordSaving(true)
    try {
      const data = await fetchJSON<CustomerAuthResponse>('/api/v1/customer/account', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          current_password: passwordForm.current_password,
          new_password: passwordForm.new_password,
        }),
      })
      setUser(data.user)
      setPasswordModalOpen(false)
      setPasswordForm({
        current_password: '',
        new_password: '',
        confirm_password: '',
      })
      message.success('密码已修改')
    } catch (error) {
      message.error(error instanceof Error ? error.message : '修改密码失败')
    } finally {
      setPasswordSaving(false)
    }
  }

  async function copyImportURL(link: CustomerLinkView, name?: string) {
    if (!link.import_url) {
      message.warning('当前链路没有可复制的客户端链接')
      return
    }
    try {
      await navigator.clipboard.writeText(customerLinkImportURL(link, name ?? remarkDrafts[link.assignment_id], nodeImportTarget))
      message.success('客户端链接已复制')
    } catch {
      message.error('复制失败，请手动复制')
    }
  }

  function openClashSubscriptionModal() {
    if (!subscriptionURL) {
      message.warning('当前服务端暂未返回订阅地址，请先发布新版 Server')
      return
    }
    setSubscriptionModalOpen(true)
  }

  function closeSubscriptionModal() {
    setSubscriptionModalOpen(false)
  }

  async function copyClashSubscriptionURL() {
    if (!subscriptionURL) {
      message.warning('当前服务端暂未返回订阅地址，请先发布新版 Server')
      return
    }
    try {
      await navigator.clipboard.writeText(new URL(subscriptionURL, window.location.origin).toString())
      message.success('Clash/Mihomo 订阅已复制')
      closeSubscriptionModal()
    } catch {
      message.error('复制失败，请手动复制')
    }
  }

  async function refreshClashSubscriptionURL() {
    setSubscriptionRefreshing(true)
    try {
      const data = await fetchJSON<CustomerSubscriptionURLResponse>('/api/v1/customer/subscription/refresh', { method: 'POST' })
      setOverview((current) => current ? {
        ...current,
        clash_subscription_url: data.clash_subscription_url,
        mihomo_subscription_url: data.mihomo_subscription_url,
      } : current)
      message.success('订阅链接已刷新，旧链接已失效')
    } catch (error) {
      message.error(error instanceof Error ? error.message : '刷新订阅链接失败')
    } finally {
      setSubscriptionRefreshing(false)
    }
  }

  if (sessionLoading) {
    return (
      <div className="login-shell">
        <Spin size="large" />
      </div>
    )
  }

  if (!user) {
    return (
      <LoginScreen
        consoleAppearance
        audience="customer"
        title="授权链路面板"
        subtitle="使用授权账号登录，查看链路与订阅"
        loginForm={loginForm}
        loginLoading={loginLoading}
        onChange={setLoginForm}
        onLogin={login}
      />
    )
  }

  return (
    <div className="page-shell customer-page-shell">
      <div className="customer-shell customer-dashboard-shell">
        <header className="customer-mobile-header">
          <div>
            <div className="eyebrow">授权链路</div>
            <Title level={2}>{user.display_name || user.username}</Title>
            <Text type="secondary">{overview?.generated_at ? formatDateTime(overview.generated_at) : '等待数据同步'}</Text>
          </div>
          <div className="customer-mobile-actions">
            <CustomerThemeButton />
            <Button shape="circle" aria-label="复制 Clash/Mihomo 订阅" icon={<CopyOutlined />} title="复制 Clash/Mihomo 订阅" onClick={openClashSubscriptionModal} />
            <Button shape="circle" aria-label="修改密码" title="修改密码" icon={<LockOutlined />} onClick={openPasswordModal} />
            <Button shape="circle" aria-label="刷新" title="刷新" icon={<ReloadOutlined />} loading={overviewLoading || usageLoading} onClick={() => void refreshCustomerData()} />
            <Button shape="circle" aria-label="退出" title="退出" icon={<LogoutOutlined />} onClick={() => void logout()} />
          </div>
        </header>
        <section className="customer-mobile-summary">
          <div>
            <span>链路</span>
            <strong>{overview?.links.length || 0}</strong>
          </div>
          <div>
            <span>已解析</span>
            <strong>{(overview?.links || []).filter((link) => link.resolved).length}</strong>
          </div>
          <div>
            <span>出口地区</span>
            <strong>{exitCountryCount}</strong>
          </div>
        </section>
        <header className="customer-hero customer-dashboard-header">
          <div>
            <div className="eyebrow">授权访问 / 我的链路</div>
            <Title level={1}>{user.display_name || user.username}</Title>
          </div>
          <Space wrap className="customer-header-actions">
            <CustomerThemeButton />
            <Button icon={<CopyOutlined />} onClick={openClashSubscriptionModal}>复制 Clash/Mihomo 订阅</Button>
            <Button icon={<LockOutlined />} onClick={openPasswordModal}>修改密码</Button>
            <Button icon={<ReloadOutlined />} loading={overviewLoading || usageLoading} onClick={() => void refreshCustomerData()}>刷新</Button>
            <Button icon={<LogoutOutlined />} onClick={() => void logout()}>退出</Button>
          </Space>
        </header>
        <div className="customer-board-layout">
          <aside className="customer-board-side">
            <nav className="customer-section-nav" aria-label="客户面板菜单">
              {([
                { key: 'overview', label: '概览', icon: <DashboardOutlined /> },
                { key: 'usage', label: '流量用量', icon: <BarChartOutlined /> },
                { key: 'links', label: '授权链路', icon: <LinkOutlined /> },
              ] as const).map((item) => (
                <button
                  key={item.key}
                  type="button"
                  className={`customer-section-nav-item${activeMenu === item.key ? ' active' : ''}`}
                  aria-current={activeMenu === item.key ? 'page' : undefined}
                  onClick={() => openCustomerSection(item.key)}
                >
                  <span className="customer-section-nav-icon" aria-hidden="true">{item.icon}</span>
                  <span>{item.label}</span>
                </button>
              ))}
            </nav>
            <Card bordered={false} className="surface-card customer-board-profile">
              <Text type="secondary">看板摘要</Text>
              <div className="customer-board-score">
                <strong>{overview?.links.length || 0}</strong>
                <span>条授权链路</span>
              </div>
              <div className="customer-board-score">
                <strong>{exitCountryCount}</strong>
                <span>个出口地区</span>
              </div>
            </Card>
          </aside>

          <section className="customer-board-main">
            {activeMenu === 'overview' ? (
              <div className="customer-section-view customer-overview-view">
                <div className="customer-section-heading">
                  <div>
                    <Title level={2}>概览</Title>
                    <Text type="secondary">快速查看账号状态、授权规模和最近链路</Text>
                  </div>
                  <Button type="link" onClick={() => openCustomerSection('links')}>查看全部链路</Button>
                </div>
                <Alert
                  className="customer-policy-alert"
                  type="info"
                  showIcon
                  message="授权使用规则"
                  description="仅限已授权用户使用，可按独享或共享方式开放；禁止滥发、攻击、诈骗、爬虫滥用、扫描爆破等高风险行为。发现异常时，管理员可随时停用账号或授权链路，并停用对应 x-ui client。"
                />
                <CustomerAnnouncementBar announcements={overview?.announcements || []} onOpen={(index) => {
                  setAnnouncementIndex(index)
                  setAnnouncementModalOpen(true)
                }} />
                <div className="customer-stat-grid">
                  <Card bordered={false} className="surface-card customer-stat-card">
                    <Statistic title="已授权链路" value={overview?.links.length || 0} suffix="条" />
                  </Card>
                  <Card bordered={false} className="surface-card customer-stat-card">
                    <Statistic title="已解析链路" value={(overview?.links || []).filter((link) => link.resolved).length} suffix="条" />
                  </Card>
                  <Card bordered={false} className="surface-card customer-stat-card">
                    <Statistic title="出口地区" value={exitCountryCount} suffix="个" />
                  </Card>
                </div>
                <Card bordered={false} className="surface-card customer-recent-links-card" title="最近授权链路">
                  <Space direction="vertical" size={10} style={{ width: '100%' }}>
                    {(overview?.links || []).slice(0, 3).map((link) => (
                      <button key={link.assignment_id} type="button" className="customer-recent-link-row" onClick={() => openCustomerSection('links')}>
                        <span>
                          <strong>{customerLinkDisplayName(link, remarkDrafts[link.assignment_id])}</strong>
                          <small>{customerLinkSummaryText(link)}</small>
                        </span>
                        <Tag color={link.resolved ? 'blue' : 'orange'}>{link.resolved ? '已解析' : '待解析'}</Tag>
                      </button>
                    ))}
                    {!(overview?.links || []).length ? <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="暂无授权链路，请联系管理员开通" /> : null}
                  </Space>
                </Card>
              </div>
            ) : null}

            {activeMenu === 'usage' ? (
              <div className="customer-section-view">
                <div className="customer-section-heading">
                  <div>
                    <Title level={2}>流量用量</Title>
                    <Text type="secondary">按当前授权链路汇总上传、下载和每日消耗</Text>
                  </div>
                </div>
                <CustomerUsagePanel
                  overview={overview}
                  usage={usage}
                  range={usageRange}
                  dateFrom={usageFrom}
                  dateTo={usageTo}
                  loading={usageLoading}
                  onRangeChange={(nextRange) => {
                    setUsageRange(nextRange)
                    setUsageFrom('')
                    setUsageTo('')
                    void loadUsage(nextRange, '', '')
                  }}
                  onDateRangeChange={(from, to) => {
                    setUsageFrom(from)
                    setUsageTo(to)
                    void loadUsage(usageRange, from, to)
                  }}
                />
              </div>
            ) : null}

            {activeMenu === 'links' ? (
              <div className="customer-section-view customer-links-view">
                <div className="customer-section-heading">
                  <div>
                    <Title level={2}>授权链路</Title>
                    <Text type="secondary">查看链路拓扑、复制订阅或点击二维码查看大图</Text>
                  </div>
                  <Space wrap>
                    {overview?.links.some((link) => link.shadowrocket_import_url) ? <NodeImportTargetSelector target={nodeImportTarget} onChange={setNodeImportTarget} /> : null}
                    <Button icon={<CopyOutlined />} onClick={openClashSubscriptionModal}>复制 Clash 订阅</Button>
                  </Space>
                </div>
                <Spin spinning={overviewLoading}>
                  <Space direction="vertical" size="middle" style={{ width: '100%' }}>
                    {overview?.generated_at ? <Text type="secondary">数据更新时间：{formatDateTime(overview.generated_at)}</Text> : null}
                    {!overview?.links.length ? (
                      <Card bordered={false} className="surface-card customer-link-card">
                        <Empty description="暂无授权链路，请联系管理员开通" />
                      </Card>
                    ) : null}
                    {(overview?.links || []).map((link) => {
                      const effectiveName = customerLinkDisplayName(link, remarkDrafts[link.assignment_id])
                      const effectiveImportURL = customerLinkImportURL(link, remarkDrafts[link.assignment_id], nodeImportTarget)
                      const billingItems = customerLinkMetaItems(link)
                      return (
                      <Card key={link.assignment_id} bordered={false} className="surface-card customer-link-card">
                        <div className="customer-link-head">
                          <div className="customer-link-main">
                            <div className="customer-link-title-row">
                              {editingRemarkID === link.assignment_id ? (
                                <Input
                                  className="customer-link-remark-input"
                                  value={remarkDrafts[link.assignment_id] || ''}
                                  placeholder={link.entry_client_name}
                                  maxLength={120}
                                  autoFocus
                                  onChange={(event) => setRemarkDrafts((current) => ({ ...current, [link.assignment_id]: event.target.value }))}
                                  onPressEnter={() => void saveRemark(link)}
                                />
                              ) : (
                                <Title level={3}>{effectiveName}</Title>
                              )}
                              {editingRemarkID === link.assignment_id ? (
                                <Space size={4}>
                                  <Button size="small" type="primary" icon={<CheckOutlined />} loading={savingRemarkID === link.assignment_id} onClick={() => void saveRemark(link)} />
                                  <Button size="small" icon={<CloseOutlined />} onClick={() => {
                                    setRemarkDrafts((current) => ({ ...current, [link.assignment_id]: link.remark || '' }))
                                    setEditingRemarkID(null)
                                  }} />
                                </Space>
                              ) : (
                                <Button
                                  size="small"
                                  type="text"
                                  className="customer-remark-edit-button"
                                  icon={<EditOutlined />}
                                  title="修改备注，导入名称会同步更新"
                                  onClick={() => {
                                    setRemarkDrafts((current) => ({ ...current, [link.assignment_id]: link.remark || '' }))
                                    setEditingRemarkID(link.assignment_id)
                                  }}
                                />
                              )}
                            </div>
                            <Space wrap className="customer-link-exit-tags">
                              {link.route_type === 'iepl' ? <Tag color="blue">{routeTypeLabels.iepl}</Tag> : null}
                              {link.exit_country_code || link.exit_country_name ? <Tag color="blue">出口 <CountryFlag code={link.exit_country_code} label={link.exit_country_name} /> {link.exit_country_code || link.exit_country_name}</Tag> : null}
                              {link.exit_type ? <Tag color="blue">{link.exit_type === 'residential' ? '家宽出口' : '机房出口'}</Tag> : null}
                              {link.exit_ip ? <Tag color="geekblue">{link.exit_ip}</Tag> : null}
                              {!link.resolved ? <Tag color="orange">待解析</Tag> : null}
                              {!link.entrances?.length ? <Button
                                type="primary"
                                size="small"
                                className="customer-link-copy-button"
                                icon={<CopyOutlined />}
                                disabled={!effectiveImportURL}
                                onClick={() => void copyImportURL(link)}
                              >
                                复制链接
                              </Button> : null}
                            </Space>
                            {billingItems.length ? (
                              <div className="customer-link-meta-row" aria-label="授权链路费用和过期时间">
                                {billingItems.map((item) => (
                                  item.expiry ? (
                                    <div key={item.key} className={`customer-link-meta-item customer-link-meta-${item.key} customer-link-meta-expiry-detail`}>
                                      <div className="customer-link-meta-expiry-head">
                                        <span>{item.text}</span>
                                        <strong>{item.expiry.label}</strong>
                                      </div>
                                      {item.expiry.percent !== undefined ? (
                                        <Progress
                                          percent={item.expiry.percent}
                                          showInfo={false}
                                          size="small"
                                          strokeColor={item.expiry.strokeColor}
                                        />
                                      ) : null}
                                    </div>
                                  ) : (
                                    <span key={item.key} className={`customer-link-meta-item customer-link-meta-${item.key}`}>{item.text}</span>
                                  )
                                ))}
                              </div>
                            ) : null}
                            {link.entrances?.length && link.traffic_reported_at && !link.xray_expire_time ? <Text type="secondary">Xray 客户端未设置固定到期时间</Text> : null}
                          </div>
                          <CustomerLinkTraffic link={link} />
                        </div>

                        <div className={link.entrances?.length ? undefined : 'customer-link-visual-row'}>
                          <div className="customer-topology-scroll">
                            <CustomerTopologyMap steps={link.steps} entrances={link.entrances}
                              onCopy={entry => void copyImportURL(entranceImportLink(link, entry), entry.name)}
                              onQR={entry => setQrTarget({ link: entranceImportLink(link, entry), name: entry.name })} />
                          </div>
                          {!link.entrances?.length ? <aside className="customer-qr-inline">
                            {effectiveImportURL ? (
                              <button type="button" className="customer-qr-button" onClick={() => setQrTarget({ link })}>
                                <QRCode value={effectiveImportURL} color="#171717" bgColor="#ffffff" bordered={false} size={132} />
                                <span>点击放大</span>
                              </button>
                            ) : (
                              <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="暂无二维码" />
                            )}
                            <Text type="secondary" className="customer-link-import-hint">导入名称：{effectiveName}</Text>
                          </aside> : null}
                        </div>
                      </Card>
                      )
                    })}
                  </Space>
                </Spin>
              </div>
            ) : null}
          </section>
        </div>
      </div>

      <CustomerAnnouncementModal
        announcements={overview?.announcements || []}
        index={announcementIndex}
        open={announcementModalOpen}
        onIndexChange={setAnnouncementIndex}
        onClose={() => setAnnouncementModalOpen(false)}
        onConfirmRead={confirmAnnouncementsRead}
      />

      <CustomerSupportWidget />

      <CustomerSubscriptionModal
        open={subscriptionModalOpen}
        url={subscriptionURL}
        refreshing={subscriptionRefreshing}
        onClose={closeSubscriptionModal}
        onCopy={copyClashSubscriptionURL}
        onRefresh={refreshClashSubscriptionURL}
      />

      <Modal
        title={qrLink ? `${customerLinkDisplayName(qrLink, qrName)} 二维码` : '客户端二维码'}
        className="customer-qr-modal"
        open={Boolean(qrLink)}
        onCancel={() => setQrTarget(null)}
        footer={[
          <Button key="close" onClick={() => setQrTarget(null)}>关闭</Button>,
          <Button key="copy" type="primary" disabled={!qrLink?.import_url} onClick={() => qrLink && void copyImportURL(qrLink, qrName)}>复制链接</Button>,
        ]}
      >
        {qrLink?.import_url ? (
          <Space direction="vertical" size="middle" style={{ width: '100%', alignItems: 'center' }}>
            {qrLink.shadowrocket_import_url ? <NodeImportTargetSelector target={nodeImportTarget} onChange={setNodeImportTarget} /> : null}
            <div className="customer-qr-frame">
              <QRCode value={customerLinkImportURL(qrLink, qrName, nodeImportTarget)} color="#171717" bgColor="#ffffff" size={260} bordered={false} />
            </div>
            <Text type="secondary">导入名称：{customerLinkDisplayName(qrLink, qrName)}</Text>
          </Space>
        ) : <Empty description="暂无二维码" />}
      </Modal>

      <Modal
        title="修改密码"
        open={passwordModalOpen}
        onCancel={() => setPasswordModalOpen(false)}
        footer={[
          <Button key="cancel" onClick={() => setPasswordModalOpen(false)}>取消</Button>,
          <Button key="save" type="primary" loading={passwordSaving} onClick={() => void saveCustomerPassword()}>保存新密码</Button>,
        ]}
      >
        <Space direction="vertical" size="middle" style={{ width: '100%' }}>
          <Alert
            type="info"
            showIcon
            message="修改后会保留当前登录状态"
            description="为了账号安全，其他浏览器或设备上的登录会失效，需要使用新密码重新登录。"
          />
          <Input.Password
            value={passwordForm.current_password}
            placeholder="当前密码"
            autoComplete="current-password"
            onChange={(event) => setPasswordForm((current) => ({ ...current, current_password: event.target.value }))}
          />
          <Input.Password
            value={passwordForm.new_password}
            placeholder="新密码，至少 8 位"
            autoComplete="new-password"
            onChange={(event) => setPasswordForm((current) => ({ ...current, new_password: event.target.value }))}
          />
          <Input.Password
            value={passwordForm.confirm_password}
            placeholder="再次输入新密码"
            autoComplete="new-password"
            onChange={(event) => setPasswordForm((current) => ({ ...current, confirm_password: event.target.value }))}
            onPressEnter={() => void saveCustomerPassword()}
          />
        </Space>
      </Modal>
    </div>
  )
}

function entranceImportLink(link: CustomerLinkView, entrance: CustomerLinkEntrance): CustomerLinkView {
  return { ...link, assignment_id: entrance.assignment_id, import_name: entrance.name,
    import_url: entrance.import_url, shadowrocket_import_url: entrance.shadowrocket_import_url }
}
