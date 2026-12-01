import assert from 'node:assert/strict'
import { fileURLToPath } from 'node:url'
import { createServer } from 'vite'
import { createElement as h } from 'react'
import { act, create } from 'react-test-renderer'

const vite = await createServer({
  root: fileURLToPath(new URL('../', import.meta.url)),
  logLevel: 'silent',
  server: { host: '127.0.0.1', port: 0 },
})
let chart
try {
  const { PingHistoryChart } = await vite.ssrLoadModule('/src/components/PingHistoryChart.tsx')
  const { formatProbeName, formatProbeCity } = await vite.ssrLoadModule('/src/lib/networkProbe.ts')
  assert.equal(formatProbeName('telecom', 'Shanghai'), '上海 · 电信')
  assert.equal(formatProbeName('unicom', ' 上海 '), '上海 · 联通')
  assert.equal(formatProbeName('mobile', 'Guangzhou'), '广州 · 移动')
  assert.equal(formatProbeName('mobile', 'WUHAN'), '武汉 · 移动')
  assert.equal(formatProbeCity('Xi’an'), '西安')
  assert.equal(formatProbeName('telecom'), '电信')
  assert.equal(formatProbeCity('Other City'), 'Other City')

  const base = Date.parse('2026-11-30T10:04:00Z')
  const point = (minutes, latency, loss = 0, carrier = 'telecom') => ({ carrier, time: base + minutes * 60_000, latency, loss })
  const points = [
    { ...point(0, 175), city: 'Shanghai' },
    { ...point(1, 177), city: 'Xi’an' },
    point(2, null, 100), point(4, 176), point(5, 178),
    { ...point(4, null, null, 'unicom'), error: '读取 Globalping 在线探针失败' },
    point(5, 159.3, 0, 'mobile'),
    point(5, 900, 0, 'other'),
  ]
  const render = (metric, input = points) => h(PingHistoryChart, { points: input, metric })
  const svg = () => chart.root.findByProps({ tabIndex: 0 })
  const gaps = () => svg().findAllByProps({ className: 'ping-history-gap' })
  const press = async key => act(async () => svg().props.onKeyDown({ key, preventDefault() {} }))
  const tooltip = () => chart.root.findByProps({ role: 'status' }).findAllByType('span').map(item => item.children.join(''))
  await act(async () => { chart = create(render('latency')) })
  const [path] = chart.root.findAllByType('path')
  assert.match(path.props.d, /^M58\.00,[\d.]+ L191\.20,[\d.]+ M590\.80,[\d.]+ L724\.00,[\d.]+$/,
    'join samples from the same carrier across probe cities and break the line on missing latency')
  const legend = chart.root.findAllByProps({ 'aria-hidden': 'true' }).map(marker => marker.parent.children.at(-1))
  assert.deepEqual(legend, ['电信', '联通', '移动'])
  assert.equal(chart.root.findByType('circle').props.cx, 724, 'an isolated result gets a real point')
  assert.equal(gaps().length, 1, 'shade consecutive missing minutes without shading a partial carrier failure')
  await press('End')
  assert.deepEqual(tooltip(), ['电信 178.0 ms', '联通 无采样记录', '移动 159.3 ms'])
  await press('ArrowLeft')
  assert.equal(tooltip()[1], '联通 拨测失败 · 读取 Globalping 在线探针失败')
  await press('ArrowLeft')
  assert.equal(tooltip()[0], '电信 无采样记录', 'keyboard navigation includes missing minutes')
  await press('ArrowLeft')
  assert.equal(tooltip()[0], '电信 目标未响应')
  await act(async () => svg().props.onPointerMove({
    clientX: 458, currentTarget: { getBoundingClientRect: () => ({ width: 740, height: 218, left: 0 }) },
  }))
  assert.match(tooltip().join(' '), /电信 无采样记录/, 'hovering a gap does not snap to a previous measurement')
  await act(async () => svg().props.onPointerMove({
    clientX: 60, currentTarget: { getBoundingClientRect: () => ({ width: 740, height: 218, left: 0 }) },
  }))
  assert.equal(tooltip()[0], '电信 175.0 ms')

  const failed = { ...point(6, null, null), error: 'Globalping 测试超时' }
  await act(async () => chart.update(render('latency', [failed, point(5, 178), { ...failed, time: base }])))
  assert.equal(gaps().length, 2, 'keep recorded failures before the first and after the last success visible')
  await press('End')
  assert.equal(tooltip()[0], '电信 拨测失败 · Globalping 测试超时')
  await act(async () => chart.update(render('latency', [failed])))
  assert.equal(chart.root.findAllByProps({ tabIndex: 0 }).length, 0)
  assert.match(JSON.stringify(chart.toJSON()), /最近一次拨测失败 · /)
  assert.match(JSON.stringify(chart.toJSON()), /Globalping 测试超时/)
  await act(async () => chart.update(render('latency', [])))
  assert.match(JSON.stringify(chart.toJSON()), /这个时间段没有拨测记录/)

  const lossOnly = [point(5, null, 100, 'mobile')]
  await act(async () => chart.update(render('loss', lossOnly)))
  await press('End')
  assert.deepEqual(tooltip(), ['电信 无采样记录', '联通 无采样记录', '移动 100.0 %'])
  assert.equal(chart.root.findAllByType('circle')[0].props.cy, 12, 'a single 100% loss sample is plotted')
  await act(async () => chart.update(render('latency', lossOnly)))
  assert.equal(chart.root.findAllByProps({ tabIndex: 0 }).length, 0, 'loss-only data cannot produce latency points')
  assert.match(JSON.stringify(chart.toJSON()), /探测目标未响应/)
  console.log('Ping history carrier grouping, time span, missing data, tooltip and Chinese probe labels passed')
} finally {
  if (chart) await act(async () => chart.unmount())
  await vite.close()
}
