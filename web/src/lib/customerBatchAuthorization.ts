import type { CustomerAssignmentDraft, CustomerUser } from '../types'

export interface CustomerAuthorizationRow extends Pick<CustomerUser, 'id' | 'username' | 'display_name' | 'enabled'> {
  status: 'available' | 'current' | 'other' | 'disabled' | 'unresolved'
  entries?: { name: string; inbound_tag?: string; inbound_id: number; enabled: boolean }[]
  created?: boolean
  error?: string
}

export function authorizationLabel(row: CustomerAuthorizationRow) {
  switch (row.status) {
    case 'available': return '未授权'
    case 'current': return '当前入口已授权'
    case 'disabled': return '已授权（停用）'
    case 'other': return `已通过其他入口授权（${row.entries?.filter(entry => entry.enabled).length || 0} 条）`
    default: return '链路待确认'
  }
}

export function canAuthorize(customer?: CustomerAuthorizationRow) {
  return customer?.status === 'available'
}

export function selectableCustomerIDs(customers: CustomerAuthorizationRow[]) {
  return customers.filter(canAuthorize).map(customer => customer.id)
}

export function customerAuthorizationPayload(draft: CustomerAssignmentDraft) {
  return {
    agent_id: draft.agent_id,
    inbound_id: draft.inbound_id,
    inbound_tag: draft.inbound_tag || '',
    client_id: draft.client_id || '',
    client_email: draft.client_email || '',
    public_client_name: draft.public_client_name || '',
  }
}

export async function authorizeCustomersBatch(
  customers: CustomerAuthorizationRow[],
  selectedIDs: number[],
  submit: (ids: number[]) => Promise<CustomerAuthorizationRow[]>,
  onProgress: (completed: number, total: number) => void = () => undefined,
) {
  const byID = new Map(customers.map(customer => [customer.id, customer]))
  const selected = [...new Set(selectedIDs)]
  const ids = selected.filter(id => canAuthorize(byID.get(id)))
  const failed: { customerID: number; username: string; error: string }[] = []
  let created = 0
  let skipped = selected.length - ids.length

  // Each request resolves the topology once and rechecks grants at write time.
  const batchSize = 50
  for (let start = 0; start < ids.length; start += batchSize) {
    const batch = ids.slice(start, start + batchSize)
    const results = new Map<number, CustomerAuthorizationRow>()
    let requestError = ''
    try {
      for (const row of await submit(batch)) results.set(row.id, row)
    } catch (error) {
      requestError = error instanceof Error ? error.message : '授权失败'
    }
    for (const id of batch) {
      const customer = byID.get(id)!
      const row = results.get(id)
      if (row?.status && row.username) byID.set(id, row)
      if (!row || row.error) {
        failed.push({ customerID: id, username: customer.username, error: row?.error || requestError || '未收到授权结果' })
      } else if (row.created) {
        created++
      } else {
        skipped++
      }
    }
    onProgress(created + skipped + failed.length, selected.length)
  }
  const retryIDs = failed.filter(item => canAuthorize(byID.get(item.customerID))).map(item => item.customerID)
  return { customers: [...byID.values()], created, skipped, failed, retryIDs }
}
