import { useState } from 'react'

export type PingHistoryMetric = 'latency' | 'loss'
export type PingPoint = { time: number; latency: number | null; loss: number | null }
interface Series {
  name: string
  points: PingPoint[]
}

const minuteMS = 60_000
const colors = ['#408df4', '#24a874', '#d98632', '#aa76dd', '#dc627e', '#2aabb7', '#889b3a', '#7178ed']
const shortTime = new Intl.DateTimeFormat('zh-CN', { timeZone: 'Asia/Shanghai', hour: '2-digit', minute: '2-digit', hour12: false })
const longTime = new Intl.DateTimeFormat('zh-CN', { timeZone: 'Asia/Shanghai', month: 'numeric', day: 'numeric', hour: '2-digit', minute: '2-digit', hour12: false })

export function PingHistoryChart({ series, metric, from, to }: { series: Series[]; metric: PingHistoryMetric; from: number; to: number }) {
  const [selectedMinute, setSelectedMinute] = useState<number | null>(null)
  const count = Math.max(1, Math.round((to - from) / minuteMS))
  const current = selectedMinute == null ? null : Math.min(selectedMinute, count - 1)
  const time = current == null ? null : from + current * minuteMS
  const unit = metric === 'latency' ? 'ms' : '%'
  const formatTime = count > 24 * 60 ? longTime : shortTime
  const width = 740
  const height = 218
  const left = 58
  const right = width - 16
  const top = 12
  const bottom = height - 30
  let ceiling = metric === 'loss' ? 100 : 10
  if (metric === 'latency') {
    for (const line of series) {
      for (const point of line.points) ceiling = Math.max(ceiling, point.latency ?? 0)
    }
    ceiling = Math.ceil(ceiling / 10) * 10
  }
  const x = (timestamp: number) => left + (timestamp - from) / (to - from) * (right - left)
  const y = (value: number) => bottom - (bottom - top) * value / ceiling

  function path(points: PingPoint[]) {
    let previous: number | null = null
    const segments: string[] = []
    for (const point of points) {
      const value = point[metric]
      if (value === null) {
        previous = null
        continue
      }
      const visible = previous !== null && point.time - previous === minuteMS
      const position = x(point.time).toFixed(2) + ',' + y(value).toFixed(2)
      segments.push((visible ? 'L' : 'M') + position)
      if (!visible) segments.push('h0.01')
      previous = point.time
    }
    return segments.join(' ')
  }

  return <div>
    <div style={{ position: 'relative', minHeight: 140, height: 'clamp(140px, 34vw, 270px)' }}>
      <div className="speed-history-plot">
        <svg viewBox={'0 0 ' + width + ' ' + height} role="img" aria-label={metric === 'latency' ? '三网平均延迟趋势' : '三网丢包率趋势'} tabIndex={0}
          onPointerMove={event => {
            const bounds = event.currentTarget.getBoundingClientRect()
            const scale = Math.min(bounds.width / width, bounds.height / height)
            if (scale <= 0) return
            const position = (event.clientX - bounds.left - (bounds.width - width * scale) / 2) / scale
            setSelectedMinute(Math.max(0, Math.min(count - 1, Math.round((position - left) / (right - left) * count))))
          }}
          onPointerLeave={() => setSelectedMinute(null)}
          onBlur={() => setSelectedMinute(null)}
          onKeyDown={event => {
            if (!['ArrowLeft', 'ArrowRight', 'Home', 'End', 'Escape'].includes(event.key)) return
            event.preventDefault()
            if (event.key === 'Escape') setSelectedMinute(null)
            if (event.key === 'Home') setSelectedMinute(0)
            if (event.key === 'End') setSelectedMinute(count - 1)
            if (event.key === 'ArrowLeft') setSelectedMinute(Math.max(0, (current ?? count) - 1))
            if (event.key === 'ArrowRight') setSelectedMinute(Math.min(count - 1, (current ?? -1) + 1))
          }}>
          {[0, 1, 2, 3, 4].map(step => {
            const value = ceiling * step / 4
            return <g key={step}>
              <line className="speed-history-grid" x1={left} x2={right} y1={y(value)} y2={y(value)} />
              <text x={left - 7} y={y(value) + 4} textAnchor="end">{Number(value.toFixed(1))}{unit}</text>
            </g>
          })}
          {[0, 1, 2, 3, 4].map(step => {
            const tick = from + Math.floor(count * step / 4) * minuteMS
            return <text key={step} x={x(tick)} y={height - 9} textAnchor={step === 0 ? 'start' : step === 4 ? 'end' : 'middle'}>{formatTime.format(tick)}</text>
          })}
          {series.map((line, index) => <path key={line.name} className="speed-history-series" stroke={colors[index % colors.length]} d={path(line.points)} />)}
          {time != null && <line className="speed-history-crosshair" x1={x(time)} x2={x(time)} y1={top} y2={bottom} />}
        </svg>
        {time != null && <div className="speed-history-tooltip" role="status" style={(current ?? 0) < count / 2 ? { right: 12 } : { left: 12 }}>
          <time>{longTime.format(time)}</time>
          {series.map(line => {
            const value = line.points.find(point => point.time === time)?.[metric]
            return <span key={line.name}>{line.name} {value == null ? '—' : value.toFixed(1) + ' ' + unit}</span>
          })}
        </div>}
      </div>
    </div>
    <div style={{ display: 'flex', flexWrap: 'wrap', gap: '4px 16px', justifyContent: 'center', fontSize: 12 }}>
      {series.map((line, index) => <span key={line.name}><span style={{ color: colors[index % colors.length] }} aria-hidden="true">● </span>{line.name}</span>)}
    </div>
  </div>
}
