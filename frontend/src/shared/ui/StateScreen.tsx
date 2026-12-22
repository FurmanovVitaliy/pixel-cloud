import { Check, CircleAlert, Search } from 'lucide-react'
import type { ReactNode } from 'react'

const icons = {
  success: <Check className="size-12 text-ok" strokeWidth={3} aria-hidden />,
  empty: <Search className="size-20 text-faint" strokeWidth={2.4} aria-hidden />,
  error: <CircleAlert className="size-20 text-danger" strokeWidth={2.2} aria-hidden />,
}

// StateScreen: one outcome alone in the middle of the space it is given — an icon, a title,
// a line of explanation and, when there is a way on, a single action. A phone on its side has
// little height: the icon is smaller and the gaps shrink, so the action stays in sight. The
// column is wide enough for a line of explanation to stay one line, or two, on a large screen.
export function StateScreen({
  kind,
  title,
  text,
  action,
}: {
  kind: keyof typeof icons
  title: string
  text: string
  action?: ReactNode
}) {
  return (
    <div
      role={kind === 'error' ? 'alert' : 'status'}
      className="grid h-full place-items-center px-5 py-10 text-center short:py-0"
    >
      <div className="flex max-w-[48rem] flex-col items-center">
        <span className="flex short:[&>svg]:size-10">{icons[kind]}</span>
        <h2 className="mt-7 text-[22px] font-bold tracking-[-0.01em] short:mt-2">{title}</h2>
        <p className="mt-2 text-[15px] leading-relaxed text-muted text-balance">{text}</p>
        {action && <div className="mt-8 short:mt-4">{action}</div>}
      </div>
    </div>
  )
}
