import { useRef, useState } from 'react'
import type { MessageInstance } from 'antd/es/message/interface'
import type { CustomerAdminView } from '../types'
import { fetchJSON } from '../lib/appHelpers'
import { DEFAULT_ACCOUNT_PASSWORD, emptyCustomerForm, type CustomerFormState } from '../components/CustomerManagementHelpers'
import type { useAccountDirectory } from './useAccountDirectory'

type Options = Pick<ReturnType<typeof useAccountDirectory>, 'selectedCustomerID' | 'setSelectedCustomerID' | 'setCustomers' | 'setAreaManagers' | 'loadCustomers' | 'loadAreaManagers'> & {
  canManageAreaManagers: boolean
  message: MessageInstance
  onCustomerDeleted: (wasSelected: boolean) => void
}

function customerBillingPayload(form: CustomerFormState) {
  return {
    mode: form.billing_mode,
    amount: Number(form.billing_amount || 0),
    currency: form.billing_currency,
    cycle: form.billing_cycle,
    start_date: form.billing_start_date.trim(),
    expire_date: form.billing_expire_date.trim(),
  }
}

export function useCustomerAccounts({ canManageAreaManagers, message, selectedCustomerID, setSelectedCustomerID, setCustomers, setAreaManagers, loadCustomers, loadAreaManagers, onCustomerDeleted }: Options) {
  const [savingCustomer, setSavingCustomer] = useState(false)
  const [changingCustomerStatusIDs, setChangingCustomerStatusIDs] = useState<number[]>([])
  const customerStatusPendingRef = useRef(new Set<number>())
  const [resettingCustomerID, setResettingCustomerID] = useState<number | null>(null)
  const [customerCreateModalOpen, setCustomerCreateModalOpen] = useState(false)
  const [customerEditModalOpen, setCustomerEditModalOpen] = useState(false)
  const [customerForm, setCustomerForm] = useState<CustomerFormState>(emptyCustomerForm)
  const [customerCreateForm, setCustomerCreateForm] = useState<CustomerFormState>(emptyCustomerForm)

  function openCustomerCreateModal() {
    setCustomerCreateForm({
      ...emptyCustomerForm,
      password: DEFAULT_ACCOUNT_PASSWORD,
    })
    setCustomerCreateModalOpen(true)
  }

  function openCustomerEditModal(record: CustomerAdminView) {
    const billing = record.billing
    setSelectedCustomerID(record.id)
    setCustomerForm({
      username: record.username,
      password: '',
      display_name: record.display_name || record.username,
      enabled: record.enabled,
      front_proxy_node_ids: (record.front_proxies || []).map((item) => item.id),
      owner_area_manager_id: record.owner_type === 'area_manager' ? record.owner_id || 0 : 0,
      billing_mode: billing?.mode === 'customer_total' ? 'customer_total' : 'assignment',
      billing_amount: Number(billing?.amount || 0),
      billing_currency: billing?.currency === 'USDT' ? 'USDT' : 'CNY',
      billing_cycle: (['month', 'quarter', 'semiannual', 'year'] as const).includes(billing?.cycle as 'month' | 'quarter' | 'semiannual' | 'year') ? billing?.cycle as 'month' | 'quarter' | 'semiannual' | 'year' : 'month',
      billing_start_date: billing?.start_date || '',
      billing_expire_date: billing?.expire_date || '',
    })
    setCustomerEditModalOpen(true)
  }

  async function createCustomer() {
    if (!customerCreateForm.username.trim()) {
      message.warning('请填写用户用户名')
      return
    }
    if (customerCreateForm.password.length < 8) {
      message.warning('新用户密码至少 8 位')
      return
    }
    setSavingCustomer(true)
    try {
      const created = await fetchJSON<CustomerAdminView>('/api/v1/admin/customers', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          username: customerCreateForm.username.trim(),
          password: customerCreateForm.password,
          display_name: customerCreateForm.display_name.trim(),
          enabled: customerCreateForm.enabled,
          front_proxy_node_ids: customerCreateForm.front_proxy_node_ids,
          ...(canManageAreaManagers ? { owner_area_manager_id: customerCreateForm.owner_area_manager_id } : {}),
          ...(canManageAreaManagers ? { billing: customerBillingPayload(customerCreateForm) } : {}),
        }),
      })
      message.success('用户已创建')
      setCustomerCreateModalOpen(false)
      setCustomerCreateForm(emptyCustomerForm)
      await loadCustomers()
      setSelectedCustomerID(created.id)
      if (canManageAreaManagers) {
        await loadAreaManagers()
      }
    } catch (error) {
      message.error(error instanceof Error ? error.message : '创建用户失败')
    } finally {
      setSavingCustomer(false)
    }
  }

  async function toggleCustomerStatus(record: CustomerAdminView) {
    if (customerStatusPendingRef.current.has(record.id)) {
      return
    }
    customerStatusPendingRef.current.add(record.id)
    setChangingCustomerStatusIDs((current) => [...current, record.id])
    try {
      const updated = await fetchJSON<CustomerAdminView>(`/api/v1/admin/customers/${record.id}`, {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ enabled: !record.enabled }),
      })
      setCustomers((current) => current.map((item) => item.id === updated.id ? updated : item))
      setAreaManagers((current) => current.map((manager) => ({
        ...manager,
        customers: manager.customers?.map((item) => item.id === updated.id ? updated : item),
      })))
      setCustomerForm((current) => current.username === updated.username ? { ...current, enabled: updated.enabled } : current)
      message.success(`用户已${updated.enabled ? '启用' : '禁用'}`)
    } catch (error) {
      message.error(error instanceof Error ? error.message : '切换用户状态失败')
    } finally {
      customerStatusPendingRef.current.delete(record.id)
      setChangingCustomerStatusIDs((current) => current.filter((id) => id !== record.id))
    }
  }

  async function saveCustomer() {
    if (!customerForm.username.trim()) {
      message.warning('请填写用户用户名')
      return
    }
    if (!selectedCustomerID && customerForm.password.length < 8) {
      message.warning('新用户密码至少 8 位')
      return
    }
    setSavingCustomer(true)
    try {
      const payload = {
        username: customerForm.username.trim(),
        password: customerForm.password,
        display_name: customerForm.display_name.trim(),
        enabled: customerForm.enabled,
        front_proxy_node_ids: customerForm.front_proxy_node_ids,
        ...(canManageAreaManagers ? { owner_area_manager_id: customerForm.owner_area_manager_id } : {}),
        ...(canManageAreaManagers ? { billing: customerBillingPayload(customerForm) } : {}),
      }
      if (selectedCustomerID) {
        await fetchJSON<CustomerAdminView>(`/api/v1/admin/customers/${selectedCustomerID}`, {
          method: 'PUT',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(payload),
        })
        message.success('用户已更新')
      } else {
        const created = await fetchJSON<CustomerAdminView>('/api/v1/admin/customers', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(payload),
        })
        setSelectedCustomerID(created.id)
        message.success('用户已创建')
      }
      setCustomerForm((current) => ({ ...current, password: '' }))
      setCustomerEditModalOpen(false)
      await loadCustomers()
      if (canManageAreaManagers) {
        await loadAreaManagers()
      }
    } catch (error) {
      message.error(error instanceof Error ? error.message : '保存用户失败')
    } finally {
      setSavingCustomer(false)
    }
  }

  async function deleteCustomer(customerID = selectedCustomerID) {
    if (!customerID) {
      return
    }
    setSavingCustomer(true)
    try {
      await fetchJSON(`/api/v1/admin/customers/${customerID}`, { method: 'DELETE' })
      if (selectedCustomerID === customerID) {
        setSelectedCustomerID(null)
        setCustomerForm(emptyCustomerForm)
      }
      setCustomerEditModalOpen(false)
      onCustomerDeleted(selectedCustomerID === customerID)
      message.success('用户已删除')
      await loadCustomers()
      if (canManageAreaManagers) {
        await loadAreaManagers()
      }
    } catch (error) {
      message.error(error instanceof Error ? error.message : '删除用户失败')
    } finally {
      setSavingCustomer(false)
    }
  }

  async function resetCustomerPassword(customerID: number) {
    setResettingCustomerID(customerID)
    try {
      await fetchJSON<CustomerAdminView>(`/api/v1/admin/customers/${customerID}/reset-password`, { method: 'POST' })
      message.success(`普通用户密码已初始化为 ${DEFAULT_ACCOUNT_PASSWORD}`)
      await loadCustomers()
      if (canManageAreaManagers) {
        await loadAreaManagers()
      }
    } catch (error) {
      message.error(error instanceof Error ? error.message : '初始化普通用户密码失败')
    } finally {
      setResettingCustomerID(null)
    }
  }

  return {
    savingCustomer,
    changingCustomerStatusIDs,
    resettingCustomerID,
    customerCreateModalOpen,
    setCustomerCreateModalOpen,
    customerEditModalOpen,
    setCustomerEditModalOpen,
    customerForm,
    setCustomerForm,
    customerCreateForm,
    setCustomerCreateForm,
    openCustomerCreateModal,
    openCustomerEditModal,
    createCustomer,
    toggleCustomerStatus,
    saveCustomer,
    deleteCustomer,
    resetCustomerPassword,
  }
}
