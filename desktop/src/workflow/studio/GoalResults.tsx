import { Fragment } from 'react'
import type { Family, GoalFacts, GoalPreview, GoalStatus } from './GoalQuery'
import { taskStatus } from './model'
import css from './TaskGoal.module.css'

function Dependencies({ family, task }: { family: Family; task: string }) {
  const { parent, ready, blocked, warnings } = family
  const waiting = blocked.filter((item) => item.waitingOn?.length).length
  return (
    <section className={css.section}>
      <h3>
        {parent === task ? '子任务' : '所属父任务'} · {parent}
      </h3>
      <p>
        依赖就绪 {ready.length} 项 · 已阻塞 {blocked.length} 项
        {waiting > 0 && `（其中等待前置 ${waiting} 项）`}
      </p>
      <ul className={css.dependencies}>
        {[...ready, ...blocked].map((item, i) => (
          <li key={item.ref} aria-current={item.ref === task || undefined}>
            <div>
              {item.ref === task && '本任务 · '}
              {item.title}
              <p>
                {taskStatus({ status: item.status, archived: false })} · {item.ref}
              </p>
            </div>
            {i < ready.length ? (
              <span>就绪</span>
            ) : (
              <span className={css.warn}>
                {item.waitingOn?.length ? '等待 ' + item.waitingOn.join('、') : '已阻塞'}
              </span>
            )}
          </li>
        ))}
      </ul>
      {warnings.map((message, i) => (
        <p className={css.warn} key={i}>
          依赖提醒 · {message}
        </p>
      ))}
    </section>
  )
}

export function TaskFacts({ facts, task }: { facts: GoalFacts; task: string }) {
  return (
    <>
      <section className={css.section}>
        <h3 className={facts.valid ? css.ok : css.warn}>
          {facts.valid ? '材料检查通过' : '材料检查未通过'}
        </h3>
        {facts.problems.map((message, i) => (
          <p className={css.warn} key={i}>
            {message}
          </p>
        ))}
        {!facts.parent && !facts.children && <p>未列出父子任务。</p>}
        {(facts.parent || facts.children) && (
          <p>材料和依赖分开检查。依赖就绪的规划中任务仍需手动启动。</p>
        )}
      </section>
      {facts.parent && <Dependencies family={facts.parent} task={task} />}
      {facts.children && <Dependencies family={facts.children} task={task} />}
    </>
  )
}

const actions = new Map([
  ['test', '编写测试'],
  ['implement', '实现'],
  ['review', '独立复审'],
  ['fix', '回修'],
  ['recheck', '复验'],
  ['commit', '提交'],
  ['finish', '完成任务'],
  ['archive', '归档'],
])
const action = (value: string) => actions.get(value) ?? '未知操作'

function Files({ names }: { names: string[] }) {
  return names.length ? (
    <ul>
      {names.map((name) => (
        <li key={name}>
          <code>{name}</code>
        </li>
      ))}
    </ul>
  ) : (
    '无'
  )
}

export function PreviewResult({
  result: p,
  handedOff,
}: {
  result: GoalPreview
  handedOff?: boolean
}) {
  const delivery = Object.entries(p.deliverables).sort(
    ([a], [b]) => Number(a.slice(2)) - Number(b.slice(2)),
  )
  const tests = new Set(p.tests)
  return (
    <section className={css.result} role="status">
      <h3>验收预览 · {handedOff ? '交接时的范围' : '尚未授权'}</h3>
      <dl>
        <dt>分支</dt>
        <dd>{p.branch}</dd>
        <dt>下一步</dt>
        <dd>
          {p.step} · {action(p.next)}
        </dd>
        <dt>授权终点</dt>
        <dd>
          {action(p.endpoint)} · 最多复审 {p.rounds} 轮
        </dd>
        <dt>允许的操作</dt>
        <dd>{p.grants.map(action).join('、')}</dd>
        <dt>实现与回修可写</dt>
        <dd>
          <Files names={p.writable.filter((path) => !tests.has(path))} />
        </dd>
        {!!p.tests.length && (
          <>
            <dt>仅测试步骤可写</dt>
            <dd>
              <Files names={p.tests} />
            </dd>
          </>
        )}
        <dt>只读文件</dt>
        <dd>
          <Files names={p.context} />
        </dd>
        <dt>实现与复审材料</dt>
        <dd>
          <Files names={p.materials} />
        </dd>
        <dt>预期失败标识</dt>
        <dd>{p.hasAssertion ? '已设置' : '未设置'}</dd>
        <dt>验收标准</dt>
        <dd>{p.criteria} 项</dd>
        {delivery.length ? (
          delivery.map(([id, files]) => (
            <Fragment key={id}>
              <dt>{id} 必交文件</dt>
              <dd>
                <Files names={files} />
              </dd>
            </Fragment>
          ))
        ) : (
          <>
            <dt>必交文件</dt>
            <dd>未指定</dd>
          </>
        )}
      </dl>
      {!p.criteria && (
        <p className={css.warn}>未识别到标准验收清单，无法逐项核对。请检查任务需求文档。</p>
      )}
      {!p.hasAssertion && <p>首次验证失败时可能需要人工核查输出并补充失败标识。</p>}
    </section>
  )
}

const reasons = {
  idle: '未启动 · 当前绑定没有共享运行',
  active: '共享运行尚未结束',
  done: '已完成授权范围 · 本次授权已结束',
  changed: '原绑定或计划已变化，请保留现场并核对原任务',
  revoked: '已撤销授权',
}
const recovery = {
  inspect: '结果或证据不足，请人工核查工作树、交付文件和评审记录。',
  reconcile: '原操作有待确认。恢复时先核对已执行的操作，不要重复执行。',
  recheck: '请核实原验证环境。恢复时将先重新运行验证。',
  'retry-checks': '尚未派发复审。请核对验证环境和成功行，恢复后须连续验证通过两次。',
  'add-assertion': '首次验证失败。请核对原输出，补充预期失败标识后再恢复。',
  'extend-rounds': '已达复审上限。确需继续时，请明确提高轮次上限。',
  resume: '请核对原文件、验证命令和权限，再到终端确认恢复。',
} satisfies Record<NonNullable<GoalStatus['recovery']>, string>

export function StatusResult({ result: s }: { result: GoalStatus }) {
  if (s.pending === 'archive')
    return (
      <section className={css.result} role="status">
        <h3>{reasons[s.reason]}</h3>
        <p className={css.warn}>待核查 · {s.step} 归档，请勿重复执行。</p>
        <p>{s.stopBlock ?? '无法确认这次运行属于当前绑定。请回原终端核实归档结果。'}</p>
      </section>
    )
  return (
    <section className={css.result} role="status">
      <h3>{reasons[s.reason]}</h3>
      {s.pending && (
        <p className={css.warn}>
          待核查 · {s.step} {action(s.pending)}，请勿重复执行。
        </p>
      )}
      {s.completed && (
        <p>
          {s.reason === 'done' ? '授权终点' : '上次已确认'} · {action(s.completed)}
          {s.skipped && '（无变更，已跳过提交）'}
        </p>
      )}
      {(s.round !== undefined || s.rounds !== undefined) && (
        <p>
          已完成复审 {s.round ?? 0} 轮{s.rounds && ` · 上限 ${s.rounds} 轮`}
        </p>
      )}
      {s.verdict && <p>复审结论 · {s.verdict === 'green' ? '通过' : '未通过'}</p>}
      {s.rechecked !== undefined && <p>恢复复验 · {s.rechecked ? '通过' : '未通过'}</p>}
      {s.reason === 'active' && !s.pending && s.next && (
        <p>
          下一步 · {s.step} {action(s.next)}
        </p>
      )}
      {!!s.missingChecks?.length && (
        <p className={css.warn}>缺少成功行 · {s.missingChecks.join('、')}</p>
      )}
      {s.incompatible && <p className={css.warn}>当前 CLI 与原运行不兼容，请升级或手动处理。</p>}
      {s.recovery && <p>恢复建议 · {recovery[s.recovery]}</p>}
      {!!s.requiredFlags?.length && <p>需补充参数 · {s.requiredFlags.join('、')}</p>}
      {s.reason === 'active' && <p>查询只显示已记录的进度。客户端活动和继续授权需另行核实。</p>}
    </section>
  )
}
