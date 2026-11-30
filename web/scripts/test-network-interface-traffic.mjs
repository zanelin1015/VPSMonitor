import assert from 'node:assert/strict'
import { fileURLToPath } from 'node:url'
import { createServer } from 'vite'
import { createElement as h } from 'react'
import { act, create } from 'react-test-renderer'

const originalWindow = globalThis.window
const originalFetch = globalThis.fetch
globalThis.window = { location: new URL('http://localhost/zanelin/monitor') }
const pending = []
globalThis.fetch = (url, init) => new Promise(resolve => pending.push({ url, signal: init.signal, resolve }))
const vite = await createServer({
  root: fileURLToPath(new URL('../', import.meta.url)), configFile: fileURLToPath(new URL('../vite.config.ts', import.meta.url)),
  logLevel: 'silent', optimizeDeps: { noDiscovery: true, include: [] }, ssr: { optimizeDeps: { noDiscovery: true, include: [] } }, server: { host: '127.0.0.1', port: 0 },
})
let renderer
try {
  const { useAgentTrafficUsage } = await vite.ssrLoadModule('/src/hooks/useAgentTrafficUsage.ts')
  const { selectNetworkInterface, networkInterfaceTrafficValue } = await vite.ssrLoadModule('/src/lib/networkInterfaceTraffic.ts')
  const card = (key, patch = {}) => ({ key, name: key, present: true, up: true, kind: 'physical', loopback: false, primary: false, received_bytes: 100, sent_bytes: 200, ...patch })
  const items = [card('docker0', { kind: 'bridge', received_bytes: 900 }), card('ens3', { primary: true }), card('lo', { loopback: true, kind: 'loopback' }), card('retired', { present: false })]
  const selected = selectNetworkInterface(items)
  assert.equal(selected.key, 'ens3', 'auto selection uses one primary NIC')
  assert.equal(networkInterfaceTrafficValue(selected, 'received'), 100)
  assert.equal(networkInterfaceTrafficValue(selected, 'sent'), 200)
  assert.equal(networkInterfaceTrafficValue(selected, 'both'), 300, 'the bridge is never added to the selected network interface')
  assert.equal(networkInterfaceTrafficValue(selectNetworkInterface(items, 'docker0'), 'both'), 1100)
  assert.equal(selectNetworkInterface(items, 'missing').key, 'ens3', 'a missing preferred NIC falls back to the primary one')
  assert.equal(selectNetworkInterface([card('lo', { loopback: true })]), undefined, 'loopback is never automatically selected')
  assert.equal(selectNetworkInterface([card('pppoe-wan', { kind: 'virtual', primary: true }), card('eth0')]).key, 'pppoe-wan', 'a routed logical WAN can be selected without also adding its parent')
  assert.equal(selectNetworkInterface([card('docker0', { kind: 'bridge' }), card('ens3')]).key, 'ens3', 'fallback prefers an active device')
  assert.equal(selectNetworkInterface(items, 'retired').key, 'retired', 'removed interfaces remain usable for historical queries')

  let usage
  function Harness({ agent = 'node a', path = 'interfaces/traffic', from = '2026-11-01' }) {
    usage = useAgentTrafficUsage(agent, path, from, '2026-11-18')
    return null
  }
  await act(async () => { renderer = create(h(Harness, {})) })
  assert.equal(pending[0].url, '/zanelin/api/v1/agents/node%20a/interfaces/traffic?from=2026-11-01&to=2026-11-18')
  await act(async () => renderer.update(h(Harness, { agent: 'node-b' })))
  assert.equal(pending[0].signal.aborted, true)
  await act(async () => pending[1].resolve(Response.json({ items: [card('node-b')] })))
  await act(async () => pending[0].resolve(Response.json({ items: [card('stale-node-a')] })))
  assert.equal(usage.data.items[0].key, 'node-b')
  await act(async () => renderer.update(h(Harness, { agent: 'node-b', path: 'realm/traffic' })))
  assert.equal(usage.data, undefined, 'Realm and NIC results must not share a request identity')
  await act(async () => pending[2].resolve(Response.json({ items: null })))
  assert.deepEqual(usage.data.items, [])
  await act(async () => usage.refresh())
  await act(async () => pending[3].resolve(Response.json({ error: 'permission denied' }, { status: 403 })))
  assert.equal(usage.error, 'permission denied')
  assert.equal(usage.data, undefined, 'an error cannot keep showing totals from the previous query')
  await act(async () => renderer.unmount())
  console.log('Single NIC statistics, primary selection, RX/TX modes, historical selection and request isolation passed')
} finally {
  renderer?.unmount()
  if (originalWindow === undefined) delete globalThis.window
  else globalThis.window = originalWindow
  globalThis.fetch = originalFetch
  await vite.close()
}
