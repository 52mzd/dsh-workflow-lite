import type { StepBadges } from '../../model/taskCalls.ts'
import { cx } from './cx.ts'
import css from './stepTitle.module.css'

function Badge(props: { kind: 'cli' | 'skill' | 'agent'; tip: string; children: string }) {
  return (
    <span
      className={css.badge}
      data-kind={props.kind}
      role="img"
      aria-label={props.tip}
      data-wl-tip={props.tip}
      data-testid={props.kind === 'cli' ? 'wl-step-cli' : 'wl-step-call'}
    >
      {props.children}
    </span>
  )
}

/** 保留原来的标题元素和截断提示。普通步骤无需额外的布局层。 */
export function StepTitle(props: {
  badges?: StepBadges
  library?: boolean
  children: React.JSX.Element
}) {
  if (!props.badges) return props.children
  const { cli, call } = props.badges
  const compact = call && !props.library
  return (
    <span
      className={cx(css.row, call && css.wrap, compact && css.compact, compact && cli && css.pair)}
    >
      {props.children}
      {cli && (
        <Badge kind="cli" tip={cli}>
          CLI
        </Badge>
      )}
      {call && (
        <Badge kind={call.kind} tip={call.tip}>
          {call.shortName}
        </Badge>
      )}
    </span>
  )
}
