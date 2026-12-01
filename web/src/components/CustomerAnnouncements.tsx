import { Button, Card, Modal, Space, Typography } from 'antd'
import { CheckCircleOutlined, CloseCircleOutlined, InfoCircleOutlined, WarningOutlined } from '@ant-design/icons'

import type { CustomerOverviewResponse } from '../types'
import { safeCustomerAnnouncementURL } from '../lib/customerPresentation'

const { Paragraph, Text } = Typography

export function CustomerAnnouncementModal(props: {
  announcements: NonNullable<CustomerOverviewResponse['announcements']>
  index: number
  open: boolean
  onIndexChange: (index: number) => void
  onClose: () => void
  onConfirmRead: () => void
}) {
  const { announcements, index, open, onIndexChange, onClose, onConfirmRead } = props
  const announcement = announcements[index]
  if (!announcement) return null
  const level = announcement.level || 'info'
  const linkURL = safeCustomerAnnouncementURL(announcement.link_url)
  const isLast = index >= announcements.length - 1

  return (
    <Modal
      className={`customer-announcement-modal customer-announcement-modal-${level}`}
      title={(
        <span className={`customer-announcement-title customer-announcement-title-${level}`}>
          {customerAnnouncementIcon(level)}
          <span>{announcement.title}</span>
        </span>
      )}
      open={open}
      centered
      width={560}
      onCancel={onClose}
      footer={[
        announcements.length > 1 ? <Text key="count" type="secondary" className="customer-announcement-count">{index + 1} / {announcements.length}</Text> : null,
        index > 0 ? <Button key="previous" onClick={() => onIndexChange(index - 1)}>上一条</Button> : null,
        !isLast ? <Button key="next" type="primary" onClick={() => onIndexChange(index + 1)}>下一条</Button> : null,
        isLast ? <Button key="close" type="primary" onClick={onConfirmRead}>我知道了</Button> : null,
      ]}
    >
      {announcement.content ? <Paragraph className="customer-announcement-content">{announcement.content}</Paragraph> : null}
      {linkURL ? (
        <Button type="primary" href={linkURL} target="_blank" rel="noreferrer">
          {announcement.link_label || '查看新联系方式'}
        </Button>
      ) : null}
    </Modal>
  )
}

export function CustomerAnnouncementBar(props: {
  announcements: NonNullable<CustomerOverviewResponse['announcements']>
  onOpen: (index: number) => void
}) {
  if (!props.announcements.length) return null
  return (
    <Card size="small" className="customer-announcement-bar" title="公告栏">
      <Space wrap>
        {props.announcements.map((announcement, index) => (
          <Button key={announcement.id} type="link" onClick={() => props.onOpen(index)}>
            {announcement.title}
          </Button>
        ))}
      </Space>
    </Card>
  )
}

function customerAnnouncementIcon(level: string) {
  switch (level) {
    case 'success':
      return <CheckCircleOutlined />
    case 'warning':
      return <WarningOutlined />
    case 'error':
      return <CloseCircleOutlined />
    default:
      return <InfoCircleOutlined />
  }
}
