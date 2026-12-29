/** 步骤、个人模板和实例共用同一份预览、复制与编辑内容。 */
import type { NodeData } from '../../../shared/types.ts'
import { taskRequest } from '../../model/taskRequest.ts'
import { PreviewCard, type PreviewEdit } from './PreviewCard.tsx'

type Props = Pick<
  React.ComponentProps<typeof PreviewCard>,
  't' | 'resetKey' | 'badge' | 'note' | 'desktop' | 'testId' | 'lines' | 'help' | 'autoEdit'
> & {
  id?: string
  data: NodeData
  name?: string
  edit: PreviewEdit
}

export function PromptField({ id, data, name, edit, ...props }: Props): React.JSX.Element {
  const { t } = props
  const request = taskRequest(data, id)
  const text = request?.text ?? data.prompt ?? ''
  const label = t(request ? 'step.request' : 'ins.prompt')
  return (
    <PreviewCard
      {...props}
      label={label}
      text={text}
      name={name ?? label}
      meta={`${label} · ${[...text].length} ${t('ins.chars')}`}
      copyLabel={t(request ? 'step.copyRequest' : 'run.copyPrompt')}
      help={request ? t('step.requestHint') : props.help}
      edit={{
        ...edit,
        placeholder: t(request ? 'step.requestPlaceholder' : 'ins.promptPlaceholder'),
        onChange: (value) => edit.onChange(request ? request.withText(value) : value),
      }}
    />
  )
}
