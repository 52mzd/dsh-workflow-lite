import { useLayoutEffect, useRef } from 'react'
import { Copy, Square, Terminal } from 'lucide-react'
import { clientName } from '../../clientHosts'
import { TextArea } from '../motion'
import { goalActions, type GoalScope } from './GoalAction'
import type { GoalQuery, GoalView } from './GoalQuery'
import shared from './ManagedDialog.module.css'
import css from './TaskGoal.module.css'

type Props = { query: GoalQuery; view: GoalView; scope: GoalScope }

function ResumeFields({ query, view }: Pick<Props, 'query' | 'view'>) {
  const { status, draft } = view
  if (!status?.requiredFlags?.length) return null
  const flags = status.requiredFlags
  return (
    <div className={css.plan}>
      {flags.includes('--verify') && (
        <label>
          原验证命令与参数（JSON 字符串数组）
          <TextArea
            required
            value={draft?.verify ?? ''}
            rows={2}
            spellCheck={false}
            placeholder={'["node","check.mjs"]'}
            onChange={(e) => query.editResume({ verify: e.target.value })}
          />
        </label>
      )}
      {flags.includes('--assertion') && (
        <label>
          {status.recovery === 'add-assertion' ? '补充预期失败标识' : '原预期失败标识'}
          <input
            required
            value={draft?.assertion ?? ''}
            spellCheck={false}
            onChange={(e) => query.editResume({ assertion: e.target.value })}
          />
        </label>
      )}
      {flags.includes('--rounds') && (
        <label>
          新的复审总上限（高于 {status.rounds} 轮，最多 50 轮）
          <input
            required
            inputMode="numeric"
            value={draft?.rounds ?? ''}
            onChange={(e) => query.editResume({ rounds: e.target.value })}
          />
        </label>
      )}
    </div>
  )
}

export function GoalHandoff({ query, view, scope }: Props) {
  const manual = useRef<HTMLTextAreaElement>(null)
  const { status, handoff, sending } = view
  const actions = goalActions(view, scope)
  useLayoutEffect(() => {
    if (handoff?.command) {
      manual.current?.focus()
      manual.current?.select()
    }
  }, [handoff])
  if (status?.pending === 'archive') return null
  if (!view.preview && status?.reason !== 'active' && !status?.actionBlock && !status?.stopBlock)
    return null
  const host = view.facts?.sessions.find((s) => s.id === view.session)?.host
  return (
    <div className={css.handoff} role="group" aria-label="共享 Goal 终端交接">
      {actions.block && actions.block !== view.facts?.block && (
        <p className={css.warn}>{actions.block}</p>
      )}
      {status?.stopBlock && status.stopBlock !== actions.block && (
        <p className={css.warn}>{status.stopBlock}</p>
      )}
      {actions.terminal && (
        <>
          <h3>
            {clientName(host)} · 终端{status ? '恢复' : '启动'}
          </h3>
          <ResumeFields query={query} view={view} />
          {status && (
            <p className={css.warn} hidden={!!actions.resume}>
              请按上方要求填写全部恢复参数。
            </p>
          )}
          <p>
            将按客户端命令行的默认设置，把任务材料、所选文件、变更和验证输出发送给模型，可能产生费用。验证会运行项目代码，请仅在可信项目的独立工作树中操作。
          </p>
          <p>
            请在官方终端核对范围并亲自输入确认码。保留当前工作台和项目，命令 5 分钟内仅可使用一次。
          </p>
          {handoff && (
            <div className={css.notice} role={handoff.canCopy ? 'alert' : 'status'}>
              {handoff.message}
              {handoff.op === 'copy' &&
                (handoff.command ? (
                  <>
                    <p>剪贴板不可用，请手动复制命令到终端。</p>
                    <TextArea
                      ref={manual}
                      readOnly
                      aria-label="共享 Goal 一次性命令"
                      value={handoff.command}
                      onChange={() => {}}
                      rows={3}
                    />
                  </>
                ) : (
                  <p>已复制命令，请粘贴到终端。</p>
                ))}
              {!handoff.canCopy && (
                <p className={css.warn}>
                  重新查询、切换会话、修改配置或再次复制会使待用命令失效。请先核对终端，再点击「查询状态」查看进度或停止。
                </p>
              )}
            </div>
          )}
          {handoff?.op !== 'copy' && (
            <div className={css.controls}>
              {!handoff && (
                <button
                  className={shared.primary}
                  disabled={!actions.open}
                  onClick={() => query.act(view, 'open', scope)}
                >
                  <Terminal size={15} />
                  {status ? '在终端恢复' : '在终端启动'}
                </button>
              )}
              <button disabled={!actions.copy} onClick={() => query.act(view, 'copy', scope)}>
                <Copy size={15} />
                复制命令
              </button>
            </div>
          )}
        </>
      )}
      {actions.cancel && (
        <div className={css.controls}>
          <p>确认停止只撤销后续权限。已执行或待核实的操作会保留，请核对现场。</p>
          <button className={css.stop} onClick={() => query.act(view, 'cancel', scope)}>
            <Square size={13} />
            停止共享 Goal
          </button>
        </div>
      )}
      {sending && (
        <p role="status">
          {sending === 'cancel' ? '正在核对运行和停止请求…' : '正在核对终端交接…'}
        </p>
      )}
    </div>
  )
}
