import { Button, Progress, Space, Tag, Typography } from 'antd'

import type { CustomerLinkEntrance, CustomerLinkStep, CustomerLinkView } from '../types'
import { formatDateTime } from '../lib/appHelpers'
import { customerTopologyStepLabel } from '../lib/customerPresentation'
import { formatBytes } from '../lib/traffic'
import { routeTypeLabels } from '../lib/agentClassification'
import { CountryFlag } from './CountryFlag'

const { Text } = Typography

const entranceStatus = {
  online: { color: 'success', label: '已上报' },
  offline: { color: 'warning', label: '有设备离线' },
  disabled: { color: 'default', label: '已停用' },
  unresolved: { color: 'warning', label: '待解析' },
}

const ixPathLabels = { forward: '途经 IX', primary: '主用 IX', backup: '备用 IX' }

export function CustomerTopologyMap({ steps, entrances = [], onCopy, onQR }: {
  steps: CustomerLinkStep[]
  entrances?: CustomerLinkEntrance[]
  onCopy: (entrance: CustomerLinkEntrance) => void
  onQR: (entrance: CustomerLinkEntrance) => void
}) {
  const visibleSteps = entrances.length ? steps.filter(step => step.role !== 'entry') : steps.length ? steps : [{ role: 'entry', label: '入口' }]
  return (
    <div className={`customer-topology-canvas${entrances.length ? ' customer-topology-multi-entrance' : ''}`} aria-label="授权链路拓扑图">
      <div className="customer-topology-track">
        {entrances.length ? <div className="customer-topology-segment customer-entrance-segment">
          <div className="customer-entrance-list">
            {entrances.map(entrance => <div className="customer-entrance-row" key={entrance.assignment_id}>
              <div className="customer-entrance-details">
                <Space wrap size={[6, 4]}>
                  <Text strong>{entrance.name}</Text>
                  {entrance.route_type ? <Tag color="blue">{routeTypeLabels[entrance.route_type]}</Tag> : null}
                  <Tag color={entranceStatus[entrance.status]?.color}>{entranceStatus[entrance.status]?.label || '待解析'}</Tag>
                </Space>
                {entrance.ix_paths?.map((path, index) => (
                  <div key={index}><Text type="secondary">{ixPathLabels[path.role]} · {path.names.join(' → ')}</Text></div>
                ))}
              </div>
              <Space size={4}>
                <Button size="small" disabled={!entrance.import_url} onClick={() => onCopy(entrance)}>复制</Button>
                <Button size="small" disabled={!entrance.import_url} onClick={() => onQR(entrance)}>二维码</Button>
              </Space>
            </div>)}
          </div>
          {visibleSteps.length ? <div className="customer-topology-edge"><span /></div> : null}
        </div> : null}
        {visibleSteps.map((step, index) => {
          const displayLabel = customerTopologyStepLabel(step)
          const showExitIP = step.role === 'exit' && Boolean(step.exit_ip)
          return (
            <div key={`${step.role}-${step.label}-${index}`} className="customer-topology-segment">
              <div className={`customer-topology-node customer-topology-node-${step.role}`}>
                <span className="customer-topology-node-icon">
                  {topologyNodeIcon(step.role)}
                  {step.role === 'exit' ? <span className="customer-topology-node-flag"><CountryFlag code={step.country_code} /></span> : null}
                </span>
                <span className="customer-topology-node-label">{displayLabel}</span>
                {showExitIP ? <span className="customer-topology-node-meta">{step.exit_ip}</span> : null}
              </div>
              {index < visibleSteps.length - 1 ? (
                <div className="customer-topology-edge">
                  <span />
                </div>
              ) : null}
            </div>
          )
        })}
      </div>
    </div>
  )
}

function topologyNodeIcon(role: string) {
  switch (role) {
    case 'entry':
      return '入口'
    case 'relay':
      return '转发'
    case 'exit':
      return '出口'
    default:
      return '节点'
  }
}

export function CustomerLinkTraffic({ link }: { link: CustomerLinkView }) {
  if (link.entrances?.length && !link.traffic_reported_at && !link.resolved) {
    return <div className="customer-link-traffic"><Text type="secondary">暂无 Xray 客户端用量</Text></div>
  }
  const trafficUsed = Math.max(0, Number(link.traffic_used_bytes || 0))
  const trafficLimit = Math.max(0, Number(link.traffic_limit_bytes || 0))
  const multiplierValue = Number(link.traffic_multiplier || 1)
  const multiplier = Number.isFinite(multiplierValue) && multiplierValue > 0 ? multiplierValue : 1
  const upload = Math.max(0, Math.round(Number(link.traffic_upload_bytes || 0) * multiplier))
  const download = Math.max(0, Math.round(Number(link.traffic_download_bytes || 0) * multiplier))
  const unlimited = trafficLimit <= 0
  const rawPercent = unlimited ? 0 : (trafficUsed / trafficLimit) * 100
  const percent = Math.min(100, rawPercent)
  const strokeColor = rawPercent > 100 ? '#ef4444' : rawPercent >= 75 ? '#f59e0b' : '#2563eb'

  return (
    <div className="customer-link-traffic" aria-label="链路流量用量">
      <div className="customer-link-traffic-head">
        <Text strong>流量用量</Text>
        <Text className="customer-link-traffic-value">
          {formatBytes(trafficUsed)} / {unlimited ? '无上限' : formatBytes(trafficLimit)}
        </Text>
      </div>
      {unlimited ? (
        <div className="customer-link-traffic-unlimited" aria-label="流量无上限">
          <span className="customer-link-traffic-track"><span className="customer-link-traffic-fill" /></span>
          <Text type="secondary">无上限</Text>
        </div>
      ) : (
        <Progress className="customer-link-traffic-progress" percent={percent} showInfo={false} strokeColor={strokeColor} />
      )}
      <div className="customer-link-traffic-detail">
        <span>上传 {formatBytes(upload)}</span>
        <span>下载 {formatBytes(download)}</span>
      </div>
      {link.traffic_reported_at ? <Text type="secondary">Xray 上报 {formatDateTime(link.traffic_reported_at)}</Text> : null}
    </div>
  )
}
