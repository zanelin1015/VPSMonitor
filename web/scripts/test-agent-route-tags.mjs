import assert from 'node:assert/strict'
import { fileURLToPath } from 'node:url'
import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { createServer } from 'vite'

const vite = await createServer({
  root: fileURLToPath(new URL('../', import.meta.url)),
  logLevel: 'silent',
  server: { host: '127.0.0.1', port: 0 },
})
try {
  const { AgentRouteTags } = await vite.ssrLoadModule('/src/components/AgentRouteTags.tsx')
  const render = agent => renderToStaticMarkup(createElement(AgentRouteTags, { agent }))
  const legacy = { entry: { classification: { network_lines: ['CN2', '9929/10099'] } } }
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
  console.log('Route tags keep direction, carrier, recognition and status distinct')
} finally {
  await vite.close()
}
