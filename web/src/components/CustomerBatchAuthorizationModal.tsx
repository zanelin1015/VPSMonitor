import { useEffect, useMemo, useRef, useState } from 'react'
import { LockOutlined } from '@ant-design/icons'
import { Alert, App, Button, Input, Modal, Popconfirm, Space, Table, Tag, Tooltip, Typography } from 'antd'
import type { CustomerAssignmentDraft } from '../types'
import { fetchJSON } from '../lib/appHelpers'
import { listPagination } from '../lib/pagination'
import { authorizationLabel, authorizeCustomersBatch, canAuthorize, customerAuthorizationPayload, selectableCustomerIDs, type CustomerAuthorizationRow } from '../lib/customerBatchAuthorization'
import { customerMatchesSearch } from '../lib/customerSearch'

function requestAuthorization(draft: CustomerAssignmentDraft, options: { preview: true } | { customer_ids: number[]; append_entry?: boolean }, signal?: AbortSignal) {
  return fetchJSON<CustomerAuthorizationRow[]>('/api/v1/admin/customers/batch-authorization', {
    method: 'POST', headers: { 'Content-Type': 'application/json' }, signal,
    body: JSON.stringify({ target: customerAuthorizationPayload(draft), ...options }),
  })
}

function AuthorizationStatus({ row }: { row: CustomerAuthorizationRow }) {
  const label = authorizationLabel(row)
  if (row.status === 'available') return <Typography.Text type="secondary">{label}</Typography.Text>
  const color = row.status === 'unresolved' || row.status === 'disabled' ? 'orange' : 'green'
  return (
    <Tooltip title={<>
      {row.status === 'unresolved' && <div>无法唯一确认客户端或转发链路，请检查绑定和最新采集。</div>}
      {row.entries?.map((entry, index) => <div key={index}>
        {entry.name}{entry.inbound_tag && entry.inbound_tag !== entry.name ? ` · ${entry.inbound_tag}` : ''} · #{entry.inbound_id}{entry.enabled ? '' : '（停用）'}
      </div>)}
    </>}>
      <Tag color={color} tabIndex={0} style={{ marginInlineEnd: 0 }}>{label}</Tag>
    </Tooltip>
  )
}

export function CustomerBatchAuthorizationModal(props: {
  draft: CustomerAssignmentDraft
  onClose: () => void
  onConfigChanged: (agentID?: string) => void | Promise<void>
}) {
  const { draft, onClose, onConfigChanged } = props
  const { message } = App.useApp()
  const [customers, setCustomers] = useState<CustomerAuthorizationRow[]>([])
  const [search, setSearch] = useState('')
  const [selectedIDs, setSelectedIDs] = useState<number[]>([])
  const [loading, setLoading] = useState(true)
  const [appendingID, setAppendingID] = useState<number>()
  const [error, setError] = useState('')
  const [failures, setFailures] = useState<{ customerID: number; username: string; error: string }[]>([])
  const [progress, setProgress] = useState<{ completed: number; total: number }>()
  const saving = progress !== undefined || appendingID !== undefined
  const canSubmit = !loading && !saving && selectedIDs.length > 0 && Boolean(draft.agent_id && draft.inbound_id)
  const pending = useRef(false)
  const filtered = useMemo(() => customers.filter(customer => customerMatchesSearch(customer, search)), [customers, search])
  const selectable = useMemo(() => selectableCustomerIDs(filtered), [filtered])
  const targetName = draft.public_client_name || draft.client_email || draft.inbound_tag || '当前节点'

  useEffect(() => {
    const controller = new AbortController()
    setLoading(true)
    setCustomers([])
    setSelectedIDs([])
    setError('')
    setFailures([])
    void requestAuthorization(draft, { preview: true }, controller.signal).then(data => {
      if (!controller.signal.aborted) setCustomers(data || [])
    }).catch(reason => {
      if (!controller.signal.aborted) setError(reason instanceof Error ? reason.message : '获取用户失败')
    }).finally(() => {
      if (!controller.signal.aborted) setLoading(false)
    })
    return () => controller.abort()
  }, [draft])

  async function refresh() {
    try { await onConfigChanged(draft.agent_id) }
    catch { message.warning('授权已保存，刷新数据失败，请手动刷新') }
  }

  async function appendEntry(customer: CustomerAuthorizationRow) {
    setAppendingID(customer.id)
    const [row] = await requestAuthorization(draft, { customer_ids: [customer.id], append_entry: true })
    if (row?.id !== customer.id) throw new Error('未收到追加入口结果')
    if (row.status) setCustomers(current => current.map(item => item.id === row.id ? row : item))
    if (row.error) throw new Error(row.error)
    if (row.created) {
      message.success(`已为 ${customer.username} 追加当前入口`)
      await refresh()
    } else message.info('当前入口已授权，无需重复追加')
  }

  async function submit(appendTo?: CustomerAuthorizationRow) {
    if (pending.current || (appendTo ? appendTo.status !== 'other' : !canSubmit)) return
    pending.current = true
    try {
      if (appendTo) {
        await appendEntry(appendTo)
        return
      }
      setError('')
      setFailures([])
      setProgress({ completed: 0, total: selectedIDs.length })
      const result = await authorizeCustomersBatch(customers, selectedIDs,
        ids => requestAuthorization(draft, { customer_ids: ids }),
        (completed, total) => setProgress({ completed, total }),
      )
      setCustomers(result.customers)
      setSelectedIDs(result.retryIDs)
      setFailures(result.failed)
      const summary = `新增授权 ${result.created} 位，跳过已授权 ${result.skipped} 位`
      if (result.failed.length) message.warning(`${summary}，失败 ${result.failed.length} 位`)
      else message.success(summary)
      if (result.created) await refresh()
      if (!result.failed.length && !result.skipped) onClose()
    } catch (reason) {
      if (appendTo) message.error(reason instanceof Error ? reason.message : '追加入口失败')
      else setError(reason instanceof Error ? reason.message : '批量授权失败')
    } finally {
      pending.current = false
      setAppendingID(undefined)
      setProgress(undefined)
    }
  }

  return <Modal
    open title="批量授权给用户" width={800} style={{ top: 24 }}
    styles={{ body: { maxHeight: 'calc(100dvh - 200px)', overflowY: 'auto', overflowX: 'hidden' } }}
    onCancel={() => { if (!pending.current) onClose() }}
    closable={!saving} maskClosable={!saving} keyboard={!saving}
    footer={[
      <Button key="cancel" disabled={saving} onClick={onClose}>取消</Button>,
      <Button key="submit" type="primary" loading={Boolean(progress)} disabled={!canSubmit} onClick={() => void submit()}>
        {progress ? `正在授权 ${progress.completed}/${progress.total}` : `授权给 ${selectedIDs.length} 位用户`}
      </Button>,
    ]}
  >
    <Space direction="vertical" size="middle" style={{ width: '100%' }}>
      <Alert type="info" showIcon message={targetName} description="批量授权仅新增未授权用户，费用继承节点默认价。已通过其他入口授权的用户可单独追加入口。" />
      {error ? <Alert type="error" showIcon message={error} action={<Button size="small" onClick={onClose}>关闭后重试</Button>} /> : null}
      {failures.length ? <Alert type="warning" showIcon message="以下用户未完成授权，请核对后重试" description={<ul style={{ margin: 0, paddingLeft: 20 }}>{failures.map(item => <li key={item.customerID}>{item.username}：{item.error}</li>)}</ul>} /> : null}
      <Input.Search aria-label="搜索授权用户" placeholder="搜索用户名 / 显示名称" allowClear value={search} disabled={saving} onChange={event => setSearch(event.target.value)} />
      <Space wrap>
        <Button size="small" disabled={loading || saving || !selectable.length} onClick={() => setSelectedIDs(current => [...new Set([...current, ...selectable])])}>全选搜索结果</Button>
        <Button size="small" disabled={saving || !selectedIDs.length} onClick={() => setSelectedIDs([])}>清空选择</Button>
        <Typography.Text type="secondary">已选择 {selectedIDs.length} 位 · 搜索结果 {filtered.length} 位</Typography.Text>
      </Space>
      <Table<CustomerAuthorizationRow>
        size="small" loading={loading} rowKey="id" dataSource={filtered}
        pagination={listPagination}
        scroll={{ x: 660 }}
        rowSelection={{
          selectedRowKeys: selectedIDs, preserveSelectedRowKeys: true,
          onChange: keys => setSelectedIDs(keys.map(Number)),
          getCheckboxProps: customer => ({
            disabled: saving || !canAuthorize(customer),
            'aria-label': `选择用户 ${customer.username}`,
          }),
          renderCell: (_checked, customer, _index, checkbox) => {
            if (canAuthorize(customer)) return checkbox
            const label = authorizationLabel(customer)
            return (
              <Tooltip title={label}>
                <span className="customer-authorization-locked" role="img" aria-label={`${customer.username} ${label}`}>
                  <LockOutlined aria-hidden />
                </span>
              </Tooltip>
            )
          },
        }}
        columns={[
          { title: '用户名', dataIndex: 'username', render: (username: string) => <span style={{ overflowWrap: 'anywhere' }}>{username}</span> },
          { title: '显示名称', dataIndex: 'display_name', render: (name?: string) => name || '-' },
          { title: '账号状态', width: 100, render: (_, customer) => <Tag color={customer.enabled ? 'blue' : 'default'}>{customer.enabled ? '启用' : '禁用'}</Tag> },
          { title: '授权状态', width: 300, render: (_, customer) => <Space size={4} wrap>
            <AuthorizationStatus row={customer} />
            {customer.status === 'other' && <Popconfirm
              title={`为 ${customer.username} 追加入口？`}
              description={`将新增「${targetName}」，保留已有入口和费用设置。`}
              okText="确认追加" cancelText="取消" disabled={saving}
              onConfirm={() => submit(customer)}
            >
              <Button size="small" type="link" disabled={saving} loading={appendingID === customer.id}>追加入口</Button>
            </Popconfirm>}
          </Space> },
        ]}
        locale={{ emptyText: error ? '用户列表加载失败' : search ? '未找到匹配用户' : '暂无可管理用户' }}
      />
    </Space>
  </Modal>
}
