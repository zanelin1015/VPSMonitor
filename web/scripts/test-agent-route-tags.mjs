import assert from 'node:assert/strict'
import { fileURLToPath } from 'node:url'
import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { act, create } from 'react-test-renderer'
import { createServer } from 'vite'

const vite = await createServer({
  root: fileURLToPath(new URL('../', import.meta.url)),
  logLevel: 'silent',
  server: { host: '127.0.0.1', port: 0 },
  plugins: [{
    name: 'route-check-panel-test',
    enforce: 'pre',
    transform(code, id) {
      if (id.endsWith('/AgentRouteCheckPanel.tsx')) return code.replace("from 'antd'", "from 'virtual:route-check-panel-antd'")
    },
    resolveId(id) {
      if (id === 'virtual:route-check-panel-antd') return '\0route-check-panel-antd'
    },
    load(id) {
      if (id !== '\0route-check-panel-antd') return
      return `
        import { createElement as h } from 'react'
        const text = ({children}) => h('span', null, children)
        export const Alert = ({message, description}) => h('div', null, message, description)
        export const Button = ({children, loading, onClick}) => h('button', { disabled: loading, onClick }, children)
        export const Card = ({title, extra, children}) => h('div', null, title, extra, children)
        export const Segmented = ({options, value, onChange}) => h('select', {value, onChange: event => onChange(event.target.value)}, options.map(option => h('option', {key: option, value: option}, option)))
        export const Space = ({children}) => h('div', null, children)
        export const Table = () => null
        export const Tag = text
        export const Typography = { Text: text }
      `
    },
  }],
})
const originalWindow = globalThis.window
const originalFetch = globalThis.fetch
let panel
try {
  const { AgentRouteTags } = await vite.ssrLoadModule('/src/components/AgentRouteTags.tsx')
  const render = agent => renderToStaticMarkup(createElement(AgentRouteTags, { agent }))
  const legacy = { entry: { classification: { purposes: ['xray_line'], network_lines: ['CN2', '9929/10099'] } } }
  assert.match(render(legacy), /方向未知.*CN2.*9929\/10099/)
  assert.equal(render({}), '')

  const markup = render({
    ...legacy,
    route_paths: [
      { carrier: 'telecom', direction: 'return', lines: ['CN2'], status: 'completed' },
      { carrier: 'mobile', direction: 'forward', lines: ['CMIN2'], status: 'unreachable' },
      { carrier: 'mobile', direction: 'return', status: 'failed' },
      { carrier: 'telecom', direction: 'forward', lines: ['电信 163'], status: 'completed' },
      { carrier: 'unicom', direction: 'return', status: 'completed' },
      { carrier: 'unicom', direction: 'forward', lines: ['CN2'], status: 'completed' },
    ],
  })
  assert.match(markup, /去程.*电信 163.*联通 CN2.*移动 CMIN2.*回程.*电信 CN2.*联通 未识别.*移动 检测失败/)
  assert.match(markup, /title="CMIN2 · 目标未响应"/)
  assert.doesNotMatch(markup, /方向未知|9929\/10099/)
  assert.match(render({ ...legacy, route_paths: [
    { carrier: 'telecom', direction: 'forward', lines: ['CN2'], status: 'completed' },
    { carrier: 'telecom', direction: 'forward', ip_version: 6, lines: ['电信 163'], status: 'completed' },
  ] }), /IPv4 去程.*电信 CN2.*IPv6 去程.*电信 163/)
  const historicalPath = [{ carrier: 'telecom', direction: 'return', lines: ['CN2'], status: 'completed' }]
  for (const purpose of ['domestic_entry', 'ix_relay', 'residential_exit', 'datacenter_exit']) {
    for (const purposes of [[purpose], ['xray_line', purpose]]) {
      const entry = { classification: { ...legacy.entry.classification, purposes } }
      assert.equal(render({ entry, route_paths: historicalPath }), '', purposes.join(', '))
    }
  }
  for (const tag of ['国内入口', '家宽', 'IX']) {
    assert.equal(render({ ...legacy, tags: [tag], route_paths: historicalPath }), '', tag)
  }
  assert.equal(render({ entry: { ...legacy.entry, connection: { public_access: 'none' } }, route_paths: historicalPath }), '')

  const { AgentRouteCheckPanel } = await vite.ssrLoadModule('/src/components/AgentRouteCheckPanel.tsx')
  globalThis.window = { location: new URL('http://localhost/monitor') }
  const run = { target: '1.1.1.1', completed_at: '2026-12-01T10:00:00Z' }
  let response = { run, can_retry: true, retrying: false }
  const ipv6Run = { ...run, target: '2606:4700:4700::1111' }
  const requests = []
  globalThis.fetch = async (url, options) => {
    requests.push([url, options.method || 'GET'])
    if (url.endsWith('?family=ipv6')) {
      const retrying = options.method === 'POST'
      return Response.json({ run: ipv6Run, can_retry: !retrying, retrying }, { status: retrying ? 202 : 200 })
    }
    if (options.method === 'POST') {
      response = { ...response, can_retry: false, retrying: true }
      return Response.json(response, { status: 202 })
    }
    return Response.json(response)
  }
  const routeCheckPanel = active => createElement(AgentRouteCheckPanel, { agentID: 'client-a', active })
  await act(async () => { panel = create(routeCheckPanel(true)) })
  const button = panel.root.findByType('button')
  assert.match(JSON.stringify(panel.toJSON()), /重试失败项/)
  await act(async () => button.props.onClick())
  assert.deepEqual(requests.filter(([, method]) => method === 'POST'), [['/api/v1/agents/client-a/network-tests/route', 'POST']])
  assert.match(JSON.stringify(panel.toJSON()), /正在重试失败或未识别的线路/)
  assert.match(JSON.stringify(panel.toJSON()), /最近检测完成于/)
  await act(async () => panel.update(routeCheckPanel(false)))
  response = {
    ...response,
    can_retry: true,
    retrying: false,
    run: { ...run, last_retry: { checked: 3, failures: [
      { carrier: 'telecom', direction: 'forward', reason: '当前没有可用的运营商探针', kept_previous_line: true },
      { carrier: 'mobile', direction: 'return', reason: '回程测试超时' },
    ] } },
  }
  await act(async () => panel.update(routeCheckPanel(true)))
  const failures = panel.root.findAllByType('li')
  assert.deepEqual(failures.map(failure => failure.findByType('strong').children.join('')), ['电信去程', '移动回程'])
  assert.match(JSON.stringify(panel.toJSON()), /当前没有可用的运营商探针.*已保留此前识别的线路.*回程测试超时/)
  await act(async () => panel.update(routeCheckPanel(false)))
  response = { ...response, can_retry: false, run: { ...run, last_retry: { checked: 2 } } }
  await act(async () => panel.update(routeCheckPanel(true)))
  assert.equal(panel.root.findAllByType('button').length, 0)
  assert.match(JSON.stringify(panel.toJSON()), /最近一次重试的 2 项全部通过/)
  const select = panel.root.findByType('select')
  await act(async () => select.props.onChange({ target: { value: 'IPv6' } }))
  assert.match(JSON.stringify(panel.toJSON()), /2606:4700:4700::1111/)
  assert.doesNotMatch(JSON.stringify(panel.toJSON()), /1\.1\.1\.1/)
  await act(async () => panel.root.findByType('button').props.onClick())
  assert.deepEqual(requests.filter(([, method]) => method === 'POST').at(-1), ['/api/v1/agents/client-a/network-tests/route?family=ipv6', 'POST'])
  console.log('Route tags keep direction, carrier, recognition and status distinct, and the panel submits retries')
} finally {
  if (panel) await act(async () => panel.unmount())
  if (originalWindow === undefined) delete globalThis.window
  else globalThis.window = originalWindow
  globalThis.fetch = originalFetch
  await vite.close()
}
