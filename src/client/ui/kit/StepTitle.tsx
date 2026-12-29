import type { StepBadges } from '../../model/taskCalls.ts'
import css from './stepTitle.module.css'

function Badge(props: { kind: 'cli' | 'skill' | 'agent'; tip: string; children: string }) {
  return (
    <span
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
export function StepTitle(props: { badges: StepBadges; children: React.JSX.Element }) {
  if (!props.badges) return props.children
  const { cli, call } = props.badges
  return (
    <span className={css.stack}>
      {props.children}
      <span className={css.calls}>
        {call && (
          <Badge kind={call.kind} tip={call.tip}>
            {call.shortName}
          </Badge>
        )}
        {call && cli && <span aria-hidden="true"> · </span>}
        {cli && (
          <Badge kind="cli" tip={cli}>
            CLI
          </Badge>
        )}
      </span>
    </span>
  )
}
