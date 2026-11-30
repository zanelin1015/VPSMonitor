import type { NetworkInterfaceTrafficUsage } from '../types'

export type NetworkInterfaceTrafficMode = 'both' | 'sent' | 'received'

export function selectNetworkInterface(items: NetworkInterfaceTrafficUsage[], preferredKey?: string) {
  const preferred = items.find(item => item.key === preferredKey)
  if (preferred) return preferred
  const available = items.filter(item => item.present && item.up && !item.loopback)
  return available.find(item => item.primary) || available.find(item => item.kind === 'physical') || available[0]
}

export function networkInterfaceTrafficValue(item: Pick<NetworkInterfaceTrafficUsage, 'received_bytes' | 'sent_bytes'>, mode: NetworkInterfaceTrafficMode): number {
  if (mode === 'received') return item.received_bytes
  if (mode === 'sent') return item.sent_bytes
  return item.received_bytes + item.sent_bytes
}
