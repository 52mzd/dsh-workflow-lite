/** 步骤、个人模板和实例共用同一份预览、复制与编辑内容。 */
import type { T } from '../../i18n.ts'
import {
  presetCallDetails,
  presetCliDetails,
  presetPathNote,
  type StepPreset,
} from '../../model/library.ts'
import type { stepDetails } from '../../model/taskRequest.ts'
import { cx } from '../kit/cx.ts'
import ins from '../panel/panel.module.css'
import { Markdown } from './Markdown.tsx'
import { PreviewCard, type PreviewEdit } from './PreviewCard.tsx'

/** 只展示库里的说明。实际关联的资源和报告的产出仍由各面板单列。 */
export function TaskArtifacts({
  t,
  preset,
  readOnly,
}: {
  t: T
  preset: StepPreset
  readOnly?: boolean
}): React.JSX.Element | null {
  if (!preset.task) return null
  const calls = presetCallDetails(preset, t)
  const cli = presetCliDetails(preset, t)
  const pathNote = presetPathNote(preset, t)
  return (
    <>
      {calls.length > 0 && (
        <section className={ins.field} data-testid="wl-step-calls" aria-label={t('step.calls')}>
          {calls.map(({ kind, name, purpose }) => (
            <dl key={name} className={ins.command} data-call={kind}>
              <dt>
                <span className={ins.label}>
                  {t(kind === 'skill' ? 'step.callSkillTitle' : 'step.callAgentTitle')}
                </span>
                <code>{name}</code>
              </dt>
              <dd>{purpose}</dd>
            </dl>
          ))}
        </section>
      )}
      {cli && (
        <section className={ins.field} data-testid="wl-step-commands" aria-label={cli.title}>
          <div className={ins.label}>{cli.title}</div>
          {cli.entries.map(({ usage, purpose }) => (
            <dl key={usage} className={ins.command}>
              <dt>
                <code>{usage}</code>
              </dt>
              <dd>{purpose}</dd>
            </dl>
          ))}
        </section>
      )}
      <section className={cx(ins.field, ins.artifacts)} data-testid="wl-step-artifacts">
        <div className={ins.label}>{t('step.taskArtifacts')}</div>
        <Markdown t={t} text={t(preset.task.artifactsKey)} className={ins.artifactText} />
        {pathNote && <p className={ins.help}>{pathNote}</p>}
        {readOnly && <p className={ins.help}>{t('step.taskGuide')}</p>}
      </section>
    </>
  )
}

type Props = Pick<
  React.ComponentProps<typeof PreviewCard>,
  't' | 'resetKey' | 'badge' | 'note' | 'desktop' | 'testId' | 'lines' | 'help' | 'autoEdit'
> & {
  details: ReturnType<typeof stepDetails>
  name?: string
  edit: PreviewEdit
}

export function PromptField({ details, name, edit, ...props }: Props): React.JSX.Element {
  const { t } = props
  const { request, preset, text, readOnly } = details
  const label = t(request ? 'step.request' : 'ins.prompt')
  return (
    <>
      {text !== null && (
        <PreviewCard
          {...props}
          label={label}
          text={text}
          preserveWhitespace={readOnly}
          name={name ?? label}
          meta={`${label} · ${[...text].length} ${t('ins.chars')}`}
          copyLabel={t(request ? 'step.copyRequest' : 'run.copyPrompt')}
          help={readOnly ? undefined : request ? t('step.requestHint') : props.help}
          edit={
            readOnly
              ? undefined
              : {
                  ...edit,
                  placeholder: t(request ? 'step.requestPlaceholder' : 'ins.promptPlaceholder'),
                  onChange: (value) => edit.onChange(request ? request.withText(value) : value),
                }
          }
        />
      )}
      {preset && <TaskArtifacts t={t} preset={preset} readOnly={readOnly} />}
    </>
  )
}
