import { useMemo, useState } from 'react'
import { Empty } from 'antd'
import { carrierNames, type NetworkCarrier } from '../lib/networkProbe'

export type PingHistoryMetric = 'latency' | 'loss'
export type PingPoint = { carrier: NetworkCarrier; time: number; latency: number | null; loss: number | null; error?: string }

const minuteMS = 60_000
const carriers = [
  { id: 'telecom', color: '#408df4' },
  { id: 'unicom', color: '#24a874' },
  { id: 'mobile', color: '#d98632' },
] as const
const shortTime = new Intl.DateTimeFormat('zh-CN', { timeZone: 'Asia/Shanghai', hour: '2-digit', minute: '2-digit', hour12: false })
const longTime = new Intl.DateTimeFormat('zh-CN', { timeZone: 'Asia/Shanghai', month: 'numeric', day: 'numeric', hour: '2-digit', minute: '2-digit', hour12: false })
const dateOnly = new Intl.DateTimeFormat('zh-CN', { timeZone: 'Asia/Shanghai', dateStyle: 'short' })
const width = 740
const height = 218
const left = 58
const right = width - 16
const top = 12
const bottom = height - 30

function pingValue(point: PingPoint | undefined, metric: PingHistoryMetric) {
  const value = point?.[metric]
  return value != null && Number.isFinite(value) ? value : null
}

function pingStatus(point: PingPoint | undefined, metric: PingHistoryMetric) {
  if (!point) return '无采样记录'
  if (point.error) return '拨测失败 · ' + point.error
  if (metric === 'latency' && point.loss === 100) return '目标未响应'
  return '无有效数据'
}

function buildPlot(points: PingPoint[], metric: PingHistoryMetric) {
  let ceiling = metric === 'loss' ? 100 : 10
  let first = Infinity
  let last = -Infinity
  const lines = new Map(carriers.map(({ id, color }) => [id, { name: carrierNames[id], color, samples: new Map<number, PingPoint>() }]))
  for (const point of points) {
    const line = lines.get(point.carrier)
    if (!line || !Number.isFinite(point.time)) continue
    line.samples.set(point.time, point)
    first = Math.min(first, point.time)
    last = Math.max(last, point.time)
  }

  const availableTimes = new Set<number>()
  for (const line of lines.values()) {
    for (const [time, point] of line.samples) {
      const value = pingValue(point, metric)
      if (value == null) continue
      availableTimes.add(time)
      if (metric === 'latency') ceiling = Math.max(ceiling, value)
    }
  }
  if (!availableTimes.size) return null
  ceiling = Math.ceil(ceiling / 10) * 10

  const start = first === last ? first - minuteMS : first
  const end = first === last ? last + minuteMS : last
  const x = (time: number) => left + (time - start) / (end - start) * (right - left)
  const y = (value: number) => bottom - (bottom - top) * value / ceiling
  const minutes = Math.round((last - first) / minuteMS)
  const tickSteps = Math.min(minutes, 4)
  const ticks = tickSteps > 0
    ? Array.from({ length: tickSteps + 1 }, (_, step) => first + Math.round(minutes * step / tickSteps) * minuteMS)
    : [first]

  const gaps: { start: number; end: number }[] = []
  let gapStart = first
  for (const time of Array.from(availableTimes).sort((a, b) => a - b)) {
    if (gapStart < time) gaps.push({ start: Math.max(first, gapStart - minuteMS / 2), end: time - minuteMS / 2 })
    gapStart = time + minuteMS
  }
  if (gapStart <= last) gaps.push({ start: gapStart - minuteMS / 2, end: last })

  return {
    first, last, ticks, ceiling, start, end, gaps, x, y,
    lines: Array.from(lines.values(), line => {
      const path: string[] = []
      const isolated: Array<{ time: number; value: number }> = []
      for (const time of Array.from(line.samples.keys()).sort((a, b) => a - b)) {
        const value = pingValue(line.samples.get(time), metric)
        if (value == null) continue
        const connectedBefore = pingValue(line.samples.get(time - minuteMS), metric) != null
        const connectedAfter = pingValue(line.samples.get(time + minuteMS), metric) != null
        if (connectedBefore || connectedAfter) {
          path.push(`${connectedBefore ? 'L' : 'M'}${x(time).toFixed(2)},${y(value).toFixed(2)}`)
        } else {
          isolated.push({ time, value })
        }
      }
      return { ...line, path: path.join(' '), isolated }
    }),
  }
}

function PingHistoryEmpty({ points, metric }: { points: PingPoint[]; metric: PingHistoryMetric }) {
  const latestFailure = points.reduce<PingPoint | undefined>((latest, point) =>
    point.error && (!latest || point.time >= latest.time) ? point : latest, undefined)
  const label = metric === 'latency' ? '平均延迟' : '丢包率'
  return <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description={
    points.length === 0 ? '这个时间段没有拨测记录' :
      <div>
        <div>这个时间段没有有效的{label}数据</div>
        {latestFailure ? <div>最近一次拨测失败 · {latestFailure.error}</div> :
          points.some(point => point.loss === 100) && <div>探测目标未响应</div>}
      </div>
  } />
}

export function PingHistoryChart({ points, metric }: { points: PingPoint[]; metric: PingHistoryMetric }) {
  const [selectedTime, setSelectedTime] = useState<number | null>(null)
  const plot = useMemo(() => buildPlot(points, metric), [points, metric])
  if (!plot) return <PingHistoryEmpty points={points} metric={metric} />

  const { first, last, ticks, ceiling, start, end, gaps, lines, x, y } = plot
  const time = selectedTime != null && selectedTime >= first && selectedTime <= last ? selectedTime : null
  const unit = metric === 'latency' ? 'ms' : '%'
  const spansDates = dateOnly.format(first) !== dateOnly.format(last)

  return <div>
    <div style={{ position: 'relative', minHeight: 140, height: 'clamp(140px, 34vw, 270px)' }}>
      <div className="speed-history-plot">
        <svg viewBox={`0 0 ${width} ${height}`} role="img" aria-label={metric === 'latency' ? '三网平均延迟趋势，左右方向键逐分钟查看' : '三网丢包率趋势，左右方向键逐分钟查看'} tabIndex={0}
          onPointerMove={event => {
            const bounds = event.currentTarget.getBoundingClientRect()
            const scale = Math.min(bounds.width / width, bounds.height / height)
            if (scale <= 0) return
            const position = (event.clientX - bounds.left - (bounds.width - width * scale) / 2) / scale
            const targetTime = start + (position - left) / (right - left) * (end - start)
            setSelectedTime(Math.min(last, Math.max(first, Math.round(targetTime / minuteMS) * minuteMS)))
          }}
          onPointerLeave={() => setSelectedTime(null)}
          onBlur={() => setSelectedTime(null)}
          onKeyDown={event => {
            if (!['ArrowLeft', 'ArrowRight', 'Home', 'End', 'Escape'].includes(event.key)) return
            event.preventDefault()
            if (event.key === 'Escape') setSelectedTime(null)
            if (event.key === 'Home') setSelectedTime(first)
            if (event.key === 'End') setSelectedTime(last)
            if (event.key === 'ArrowLeft') setSelectedTime(time == null ? last : Math.max(first, time - minuteMS))
            if (event.key === 'ArrowRight') setSelectedTime(time == null ? first : Math.min(last, time + minuteMS))
          }}>
          {gaps.map(gap => <rect key={gap.start} className="ping-history-gap" x={x(gap.start)} y={top} width={x(gap.end) - x(gap.start)} height={bottom - top} />)}
          {[0, 1, 2, 3, 4].map(step => {
            const value = ceiling * step / 4
            return <g key={step}>
              <line className="speed-history-grid" x1={left} x2={right} y1={y(value)} y2={y(value)} />
              <text x={left - 7} y={y(value) + 4} textAnchor="end">{Number(value.toFixed(1))}{unit}</text>
            </g>
          })}
          {ticks.map((tick, index) => <text key={tick} x={x(tick)} y={height - 9} textAnchor={ticks.length === 1 ? 'middle' : index === 0 ? 'start' : index === ticks.length - 1 ? 'end' : 'middle'}>
            {(index === 0 || spansDates ? longTime : shortTime).format(tick)}
          </text>)}
          {lines.map(line => <g key={line.name}>
            {line.path && <path className="speed-history-series" stroke={line.color} d={line.path} />}
            {line.isolated.map(point => <circle key={point.time} cx={x(point.time)} cy={y(point.value)} r={1.8} style={{ fill: line.color }} />)}
          </g>)}
          {time != null && <g>
            <line className="speed-history-crosshair" x1={x(time)} x2={x(time)} y1={top} y2={bottom} />
            {lines.map(line => {
              const value = pingValue(line.samples.get(time), metric)
              return value == null ? null : <circle key={line.name} cx={x(time)} cy={y(value)} r={3} stroke={line.color} />
            })}
          </g>}
        </svg>
        {time != null && <div className="speed-history-tooltip ping-history-tooltip" role="status" style={time - start < (end - start) / 2 ? { right: 12 } : { left: 12 }}>
          <time>{longTime.format(time)}</time>
          {lines.map(line => {
            const sample = line.samples.get(time)
            const value = pingValue(sample, metric)
            return <span key={line.name}>{line.name} {value == null ? pingStatus(sample, metric) : value.toFixed(1) + ' ' + unit}</span>
          })}
        </div>}
      </div>
    </div>
    <div style={{ display: 'flex', flexWrap: 'wrap', gap: '4px 16px', justifyContent: 'center', fontSize: 12 }}>
      {lines.map(line => <span key={line.name}><span style={{ color: line.color }} aria-hidden="true">● </span>{line.name}</span>)}
      {gaps.length > 0 && <span><span className="ping-history-gap ping-history-gap-marker" /> 无有效数据</span>}
    </div>
  </div>
}
