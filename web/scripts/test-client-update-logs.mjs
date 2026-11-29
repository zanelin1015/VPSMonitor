import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { createRequire } from 'node:module'
import { fileURLToPath } from 'node:url'
import { build } from 'esbuild'
import { createElement } from 'react'
import { act, create } from 'react-test-renderer'
import ts from 'typescript'

const source = await readFile(new URL('../src/lib/clientUpdateLogs.ts', import.meta.url), 'utf8')
const code = ts.transpileModule(source, { compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ES2022 } }).outputText
const { clientUpdateResult, filterClientUpdateLogs } = await import(`data:text/javascript;base64,${Buffer.from(code).toString('base64')}`)
const base = { id: 1, batch_id: 'batch-one', agent_id: 'agent1', agent_name: 'HK Client', version: '0.3.35', target_version: '0.3.36', decision: 'dispatched', reason: '已下发', created_at: '2026-10-09T01:00:00Z' }
assert.equal(clientUpdateResult(base).label, '待领取')
assert.equal(clientUpdateResult({ ...base, task_status: 'running' }).label, '执行中')
assert.equal(clientUpdateResult({ ...base, task_status: 'succeeded' }).label, '已启动，待确认', 'installer launch must not claim upgrade success')
assert.equal(clientUpdateResult({ ...base, task_status: 'succeeded', confirmed_at: base.created_at }).label, '升级成功')
assert.equal(clientUpdateResult({ ...base, task_status: 'failed', task_error: 'download failed' }).detail, 'download failed')
assert.equal(clientUpdateResult({ ...base, task_status: 'failed', task_error: 'execution lease expired; retry manually' }).label, '结果未确认')
assert.equal(clientUpdateResult({ ...base, force: true }).label, '强制待领取')
const skipped = { ...base, id: 2, agent_name: 'US Client', decision: 'skipped', reason: '旧 Client 需要手动升级一次' }
assert.equal(clientUpdateResult(skipped).detail, skipped.reason)
assert.deepEqual(filterClientUpdateLogs([base, skipped], '', 'skipped'), [skipped])
assert.deepEqual(filterClientUpdateLogs([base, skipped], '手动升级', 'all'), [skipped])
assert.deepEqual(filterClientUpdateLogs([base, skipped], ' hk ', 'dispatched'), [base])
assert.equal(filterClientUpdateLogs([base], '0.3.36', 'all').length, 1)
const panel = await readFile(new URL('../src/components/ClientUpdateLogPanel.tsx', import.meta.url), 'utf8')
assert.ok(panel.includes("timeZone: 'Asia/Shanghai'"))
assert.ok(panel.includes('强制'), 'force update logs must be visibly marked')

const require = createRequire(import.meta.url)
const antdExports = Object.keys(require('antd')).filter((name) => name !== 'default')
const { outputFiles } = await build({
  entryPoints: [fileURLToPath(new URL('../src/components/AdminModals.tsx', import.meta.url))],
  bundle: true,
  format: 'cjs',
  platform: 'node',
  packages: 'external',
  jsx: 'automatic',
  write: false,
  plugins: [{
    name: 'antd-test-components',
    setup(builder) {
      builder.onResolve({ filter: /^antd$/ }, () => ({ path: 'antd', namespace: 'mock' }))
      builder.onLoad({ filter: /.*/, namespace: 'mock' }, () => ({
        resolveDir: fileURLToPath(new URL('../', import.meta.url)),
        contents: `
          import { createElement } from 'react'
          const component = (name) => ({ children, ...props }) =>
            name === 'Modal' && !props.open ? null : createElement('test-' + name, props, children)
          ${antdExports.map((name) => `export const ${name} = component('${name}')`).join('\n')}
          Input.Search = component('Search')
          Typography.Text = component('Text')
          Typography.Title = component('Title')
        `,
      }))
    },
  }],
})
const componentModule = { exports: {} }
new Function('require', 'module', 'exports', outputFiles[0].text)(require, componentModule, componentModule.exports)
const { SystemUpdateModal } = componentModule.exports

const originalWindow = globalThis.window
const originalFetch = globalThis.fetch
const requests = []
const intervals = new Set()
let renderer
globalThis.window = {
  location: new URL('http://localhost/'),
  setInterval(callback) { intervals.add(callback); return callback },
  clearInterval(callback) { intervals.delete(callback) },
}
const next = { ...base, id: 3, batch_id: 'batch-two' }
globalThis.fetch = async (url, options) => {
  requests.push([url, options.signal])
  return { ok: true, json: async () => ({ items: [base, next] }) }
}
const logEndpoint = '/api/v1/admin/updates/client-logs'
const props = {
  open: true, loading: false, latestLoading: false,
  latestInfo: { server_update_available: true, client_update_available_count: 1, supported_client_count: 1, unknown_client_count: 0, unsupported_client_count: 0 },
  onClose() {},
  onRefreshLatest() {},
  onUpdateServer() {},
  onUpdateClients: async () => ({ batch_id: next.batch_id, logs: [next] }),
  onForceUpdateClients: async () => ({ batch_id: base.batch_id, logs: [base] }),
}
const button = (label) => renderer.root.findAllByType('test-Button').find((item) => item.props.children === label)
const logTable = () => renderer.root.findAllByType('test-Table').find((table) => table.props.rowKey === 'id')
try {
  await act(async () => { renderer = create(createElement(SystemUpdateModal, props)) })
  assert.equal(logTable(), undefined)
  assert.equal(renderer.root.findAllByType('test-Alert').length, 0, 'routine warnings are hidden')
  await act(async () => button('检查最新版本').props.onClick())
  await act(async () => button('升级当前 Server').props.onClick())
  assert.equal(requests.length, 0, 'opening, refreshing and upgrading Server do not load Client logs')
  assert.equal(logTable(), undefined)

  await act(async () => button('升级历史').props.onClick())
  assert.equal(requests.at(-1)[0], logEndpoint)
  assert.deepEqual(logTable().props.dataSource, [base, next])
  const history = renderer.root.findAllByType('test-Modal').find((modal) => modal.props.title === 'Client 升级历史')
  await act(async () => history.props.onCancel())
  assert.equal(logTable(), undefined)
  assert.ok(requests.at(-1)[1].aborted)
  assert.equal(intervals.size, 0)

  await act(async () => button('下发升级到可升级 Client').props.onClick())
  assert.equal(requests.at(-1)[0], logEndpoint + '?batch_id=batch-two')
  assert.deepEqual(logTable().props.dataSource, [next], 'the current batch excludes history')
  const confirm = renderer.root.findByType('test-Popconfirm')
  assert.equal(confirm.props.okText, '确认强制升级')
  assert.ok(button('强制升级 Client'))
  await act(async () => confirm.props.onConfirm())
  assert.equal(requests.at(-1)[0], logEndpoint + '?batch_id=batch-one')
  assert.deepEqual(logTable().props.dataSource, [base], 'a new batch replaces the previous batch')
  assert.equal(intervals.size, 1)

  await act(async () => renderer.update(createElement(SystemUpdateModal, { ...props, open: false })))
  assert.equal(intervals.size, 0, 'closing stops polling')
  const requestCount = requests.length
  await act(async () => renderer.update(createElement(SystemUpdateModal, props)))
  assert.equal(logTable(), undefined, 'a reopened window starts without a current batch')
  assert.equal(requests.length, requestCount)
} finally {
  if (renderer) await act(async () => renderer.unmount())
  globalThis.window = originalWindow
  globalThis.fetch = originalFetch
}
console.log('client upgrade logs preserve status meanings, isolate batches and load history on demand')
