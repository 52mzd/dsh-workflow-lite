import type { T } from '../../i18n.ts'
import { presetCliCommands, type StepPreset } from '../../model/library.ts'
import css from './cliTitle.module.css'

export function cliTip(t: T, preset: StepPreset | undefined): string | null {
  const commands = presetCliCommands(preset)
  return commands.length ? [t('step.cliLabel'), ...commands].join('\n') : null
}

/** 保留原来的标题元素和截断提示。普通步骤无需额外的布局层。 */
export function CliTitle(props: { tip?: string | null; children: React.JSX.Element }) {
  if (!props.tip) return props.children
  return (
    <span className={css.row}>
      {props.children}
      <span
        className={css.badge}
        role="img"
        aria-label={props.tip}
        data-wl-tip={props.tip}
        data-testid="wl-step-cli"
      >
        CLI
      </span>
    </span>
  )
}
