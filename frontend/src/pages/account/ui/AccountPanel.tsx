import type { LucideIcon } from 'lucide-react'
import type { ReactNode } from 'react'
import { Link } from 'react-router'
import { Panel as AccountPanel, type PanelProps } from '@/shared/ui/Panel'
export { AccountPanel }
import { PixelArrow } from '@/shared/ui/PixelArrow'

type RowProps = {
  icon: LucideIcon
  label: string
  value?: ReactNode
}

function Row({ icon: Icon, label, value }: RowProps) {
  return (
    <>
      <Icon aria-hidden size={19} strokeWidth={1.7} className="shrink-0 text-muted" />
      <span className="min-w-0 flex-1">{label}</span>
      {value && <span className="text-[13px] font-medium text-muted">{value}</span>}
      <span aria-hidden className="rotate-180 text-faint">
        <PixelArrow back />
      </span>
    </>
  )
}

export function AccountLink({ to, ...row }: RowProps & { to: string }) {
  return (
    <Link to={to} className="account-row">
      <Row {...row} />
    </Link>
  )
}

export function AccountRow({ icon, label, value, ...panel }: RowProps & Omit<PanelProps, 'trigger' | 'title'>) {
  return <AccountPanel {...panel} title={label} trigger={<Row icon={icon} label={label} value={value} />} />
}
