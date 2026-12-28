import { useState } from 'react'
import { TextArea } from '../motion'
import type { GoalPlan, GoalQuery } from './GoalQuery'
import shared from './ManagedDialog.module.css'
import css from './TaskGoal.module.css'

const initial = {
  files: '',
  tests: '',
  read: '',
  verify: '',
  assertion: '',
  repairs: 2,
  commit: false,
  finish: false,
  archive: false,
}
const lines = (text: string) => text.split(/\r?\n/).filter((line) => line.trim())

export function previewPlan(input: typeof initial): GoalPlan {
  const { files, tests, read, verify, assertion, repairs, commit, finish, archive } = input
  return {
    files: lines(files),
    tests: lines(tests),
    read: lines(read),
    verify: verify.trim(),
    ...(assertion ? { assertion } : {}),
    repairs,
    commit,
    finish,
    archive: finish && archive,
  }
}

export function GoalPlanForm({ query, pending }: { query: GoalQuery; pending: boolean }) {
  const [draft, set] = useState(initial)
  function edit(fields: Partial<typeof initial>) {
    query.edit()
    set({ ...draft, ...fields })
  }
  return (
    <div className={css.plan}>
      <p>实现与复审材料按任务清单读取。每行填写一个项目相对路径，各类文件和验证配置不可重复。</p>
      <div className={css.paths}>
        {(
          [
            ['files', '实现与回修可写文件（必填）', 'src/main.ts'],
            ['tests', '测试文件（仅 TDD）', 'tests/main.test.ts'],
            ['read', '只读文件', 'README.md'],
          ] as const
        ).map(([key, label, placeholder]) => (
          <label key={key}>
            {label}
            <TextArea
              value={draft[key]}
              required={key === 'files'}
              spellCheck={false}
              rows={2}
              placeholder={placeholder}
              onChange={(e) => edit({ [key]: e.target.value })}
            />
          </label>
        ))}
      </div>
      <label>
        验证命令与参数（必填）
        <TextArea
          required
          value={draft.verify}
          rows={2}
          spellCheck={false}
          placeholder={'["node","check.mjs"] 或 @checks.json'}
          onChange={(e) => edit({ verify: e.target.value })}
        />
      </label>
      <p>使用 JSON 字符串数组，或用 @ 加项目相对路径指定受信的验证配置。</p>
      <label>
        预期失败标识
        <input
          value={draft.assertion}
          spellCheck={false}
          placeholder="TDD 必填。配置中已指定时留空"
          onChange={(e) => edit({ assertion: e.target.value })}
        />
      </label>
      <div className={css.options}>
        <label>
          最多回修
          <select value={draft.repairs} onChange={(e) => edit({ repairs: Number(e.target.value) })}>
            {[0, 1, 2].map((n) => (
              <option key={n} value={n}>
                {n} 次（复审 {n + 1} 轮）
              </option>
            ))}
          </select>
        </label>
        <label>
          <input
            type="checkbox"
            checked={draft.commit}
            onChange={(e) => edit({ commit: e.target.checked })}
          />
          提交
        </label>
        <label>
          <input
            type="checkbox"
            checked={draft.finish}
            onChange={(e) =>
              edit({ finish: e.target.checked, archive: e.target.checked && draft.archive })
            }
          />
          完成任务
        </label>
        <label>
          <input
            type="checkbox"
            checked={draft.archive}
            disabled={!draft.finish}
            onChange={(e) => edit({ archive: e.target.checked })}
          />
          归档
        </label>
      </div>
      <p>默认到独立复审为止。提交可单独选择，归档需先勾选完成任务。</p>
      <div className={css.controls}>
        <p>预览会保存本地材料快照，不派发模型、不执行验证，也不授予运行权限。</p>
        <button
          className={shared.primary}
          disabled={pending || !draft.files.trim() || !draft.verify.trim()}
          onClick={() => query.preview(previewPlan(draft))}
        >
          生成预览
        </button>
      </div>
    </div>
  )
}
