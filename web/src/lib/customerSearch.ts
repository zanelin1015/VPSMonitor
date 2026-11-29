import type { CustomerAdminView } from '../types'

export type CustomerSearchScope = 'account' | 'assignment'

export function customerMatchesSearch(customer: CustomerAdminView, query: string, scope: CustomerSearchScope = 'account') {
  const keyword = query.trim().toLocaleLowerCase()
  if (!keyword) return true

  const fields = scope === 'account'
    ? [customer.username, customer.display_name]
    : (customer.assignments || []).flatMap(assignment => [
        assignment.public_client_name,
        assignment.inbound_tag,
        assignment.client_id,
        assignment.client_email,
        assignment.remark,
      ])
  return fields.some(field => field?.toLocaleLowerCase().includes(keyword))
}
