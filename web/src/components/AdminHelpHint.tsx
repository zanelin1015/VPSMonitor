import type { ReactNode } from 'react'
import { Tooltip } from 'antd'
import { QuestionCircleOutlined } from '@ant-design/icons'

export function AdminHelpHint({ title, label = '查看说明' }: { title: ReactNode; label?: string }) {
  return (
    <Tooltip trigger={['click']} title={title}>
      <button type="button" className="admin-help-icon" aria-label={label}>
        <QuestionCircleOutlined aria-hidden />
      </button>
    </Tooltip>
  )
}
