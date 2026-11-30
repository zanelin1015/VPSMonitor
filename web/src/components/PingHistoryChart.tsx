import { useMemo, useState } from 'react'
import { Empty } from 'antd'
import { carrierNames, type NetworkCarrier } from '../lib/networkProbe'

export type PingHistoryMetric = 'latency' | 'loss'
export type PingPoint = { carrier: NetworkCarrier; time: number; latency: number | null; loss: number | null }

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

function buildPlot(points: PingPoint[], metric: PingHistoryMetric) {
  let ceiling = metric === 'loss' ? 100 : 10
  const availableTimes = new Set<number>()
  const lines = new Map(carriers.map(({ id, color }) => [id, { name: carrierNames[id], color, values: new Map<number, number>() }]))
  for (const point of points) {
    const line = lines.get(point.carrier)
    const value = point[metric]
    if (!line || value == null || !Number.isFinite(value) || !Number.isFinite(point.time)) continue
    line.values.set(point.time, value)
    availableTimes.add(point.time)
    if (metric === 'latency') ceiling = Math.max(ceiling, value)
  }
  const times = Array.from(availableTimes).sort((a, b) => a - b)
  if (!times.length) return null

  ceiling = Math.ceil(ceiling / 10) * 10
  // Empty time at the ends of a query must not compress the measured series.
  const first = times[0]
  const last = times[times.length - 1]
  const start = first === last ? first - minuteMS : first
  const end = first === last ? last + minuteMS : last
  const x = (time: number) => left + (time - start) / (end - start) * (right - left)
  const y = (value: number) => bottom - (bottom - top) * value / ceiling
  const minutes = Math.round((last - first) / minuteMS)
  const tickSteps = Math.min(minutes, 4)
  const ticks = tickSteps > 0
    ? Array.from({ length: tickSteps + 1 }, (_, step) => first + Math.round(minutes * step / tickSteps) * minuteMS)
    : [first]

  return {
    times, ticks, ceiling, start, end, x, y,
    lines: Array.from(lines.values(), line => {
      const points = Array.from(line.values).sort(([a], [b]) => a - b)
      const path: string[] = []
      const isolated: Array<{ time: number; value: number }> = []
      points.forEach(([time, value], index) => {
        const connectedBefore = points[index - 1]?.[0] === time - minuteMS
        const connectedAfter = points[index + 1]?.[0] === time + minuteMS
        if (connectedBefore || connectedAfter) {
          path.push(`${connectedBefore ? 'L' : 'M'}${x(time).toFixed(2)},${y(value).toFixed(2)}`)
        } else {
          isolated.push({ time, value })
        }
      })
      return { ...line, path: path.join(' '), isolated }
    }),
  }
}

function nearestSampleTime(times: number[], target: number) {
  let first = 0
  let last = times.length - 1
  while (first < last) {
    const middle = Math.floor((first + last) / 2)
    if (times[middle] < target) first = middle + 1
    else last = middle
  }
  const time = times[first]
  const before = times[first - 1]
  return first > 0 && target - before <= time - target ? before : time
}

export function PingHistoryChart({ points, metric }: { points: PingPoint[]; metric: PingHistoryMetric }) {
  const [selectedTime, setSelectedTime] = useState<number | null>(null)
  const plot = useMemo(() => buildPlot(points, metric), [points, metric])
  if (!plot) return <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="这个时间段暂无该指标的采样数据" />

  const { times, ticks, ceiling, start, end, lines, x, y } = plot
  const current = selectedTime == null ? -1 : times.indexOf(selectedTime)
  const time = current < 0 ? null : times[current]
  const unit = metric === 'latency' ? 'ms' : '%'
  const spansDates = dateOnly.format(times[0]) !== dateOnly.format(times[times.length - 1])

  return <div>
    <div style={{ position: 'relative', minHeight: 140, height: 'clamp(140px, 34vw, 270px)' }}>
      <div className="speed-history-plot">
        <svg viewBox={`0 0 ${width} ${height}`} role="img" aria-label={metric === 'latency' ? '三网平均延迟趋势，左右方向键查看采样点' : '三网丢包率趋势，左右方向键查看采样点'} tabIndex={0}
          onPointerMove={event => {
            const bounds = event.currentTarget.getBoundingClientRect()
            const scale = Math.min(bounds.width / width, bounds.height / height)
            if (scale <= 0) return
            const position = (event.clientX - bounds.left - (bounds.width - width * scale) / 2) / scale
            const targetTime = start + (position - left) / (right - left) * (end - start)
            setSelectedTime(nearestSampleTime(times, targetTime))
          }}
          onPointerLeave={() => setSelectedTime(null)}
          onBlur={() => setSelectedTime(null)}
          onKeyDown={event => {
            if (!['ArrowLeft', 'ArrowRight', 'Home', 'End', 'Escape'].includes(event.key)) return
            event.preventDefault()
            if (event.key === 'Escape') setSelectedTime(null)
            if (event.key === 'Home') setSelectedTime(times[0])
            if (event.key === 'End') setSelectedTime(times[times.length - 1])
            if (event.key === 'ArrowLeft') setSelectedTime(times[current < 0 ? times.length - 1 : Math.max(0, current - 1)])
            if (event.key === 'ArrowRight') setSelectedTime(times[Math.min(times.length - 1, current + 1)])
          }}>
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
            {line.isolated.map(point => <circle key={point.time} cx={x(point.time)} cy={y(point.value)} r={2.6} stroke={line.color} />)}
          </g>)}
          {time != null && <g>
            <line className="speed-history-crosshair" x1={x(time)} x2={x(time)} y1={top} y2={bottom} />
            {lines.map(line => {
              const value = line.values.get(time)
              return value == null ? null : <circle key={line.name} cx={x(time)} cy={y(value)} r={3} stroke={line.color} />
            })}
          </g>}
        </svg>
        {time != null && <div className="speed-history-tooltip" role="status" style={time - start < (end - start) / 2 ? { right: 12 } : { left: 12 }}>
          <time>{longTime.format(time)}</time>
          {lines.map(line => {
            const value = line.values.get(time)
            return <span key={line.name}>{line.name} {value == null ? '—' : value.toFixed(1) + ' ' + unit}</span>
          })}
        </div>}
      </div>
    </div>
    <div style={{ display: 'flex', flexWrap: 'wrap', gap: '4px 16px', justifyContent: 'center', fontSize: 12 }}>
      {lines.map(line => <span key={line.name}><span style={{ color: line.color }} aria-hidden="true">● </span>{line.name}</span>)}
    </div>
  </div>
}
