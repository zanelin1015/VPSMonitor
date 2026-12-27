import { useEffect, useState } from 'react'
import type { CustomerSubscriptionURLResponse, CustomerUser } from '../types'
import { fetchJSON } from '../lib/api'
import { customerSubscriptionURL } from '../lib/customerSubscription'
import { CustomerSubscriptionModal } from './CustomerSubscriptionModal'

export function AdminCustomerSubscriptionModal({ customer, onClose }: {
  customer: Pick<CustomerUser, 'id' | 'username' | 'display_name'>
  onClose: () => void
}) {
  const [url, setURL] = useState('')
  const [error, setError] = useState('')
  const [attempt, setAttempt] = useState(0)

  useEffect(() => {
    const controller = new AbortController()
    const { signal } = controller
    setError('')
    setURL('')
    void fetchJSON<CustomerSubscriptionURLResponse>(`/api/v1/admin/customers/${customer.id}/subscription`, { signal, cache: 'no-store' })
      .then(data => {
        if (signal.aborted) return
        const address = customerSubscriptionURL(data)
        if (address) setURL(address)
        else setError('当前用户没有可用的订阅地址')
      })
      .catch(reason => {
        if (!signal.aborted) setError(reason instanceof Error ? reason.message : '获取订阅地址失败')
      })
    return () => controller.abort()
  }, [customer.id, attempt])

  const name = customer.display_name && customer.display_name !== customer.username
    ? `${customer.display_name}（${customer.username}）` : customer.username
  return <CustomerSubscriptionModal open url={url} customerName={name} error={error}
    onRetry={() => setAttempt(current => current + 1)} onClose={onClose} />
}
