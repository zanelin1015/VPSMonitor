import type { CustomerSubscriptionURLResponse } from '../types'

export function customerSubscriptionURL(data?: Partial<CustomerSubscriptionURLResponse> | null): string {
  const address = data?.clash_subscription_url || data?.mihomo_subscription_url
  if (!address) return ''
  try {
    return new URL(address, window.location.origin).toString()
  } catch {
    return ''
  }
}
