/**
 * SpecRune 工作流的步骤定义与显式命令识别。桌面端和插件共用，只解析内容，不读取会话或文件。
 */

/** 一步：编号（`1.1`）与标题（去掉 `[required · once]` 这类方括号标记）。 */
export interface WorkflowStep {
  id: string
  title: string
}

/** 一步的触发来源：主会话自己跑的，还是子代理会话（implement / check / research）跑的。 */
export type StepVia = 'main' | 'subagent'

/** 已触发的一步：编号 + 来源；同一步两处都有时主会话优先。 */
export interface TriggeredStep {
  id: string
  via: StepVia
  /**
   * 补充证据（命令 / 派发记录），不是 `--step`。
   *
   * 区分它是因为 `shownSteps` 的补全判据是「一步 `--step` 都没有」：`task create` 命令几乎
   * 每个任务都有，算成显式进度会让图永远只画 1.0、不再按阶段补全。
   */
  signal?: true
  /** 推断出来的（1.5 / 2.4）：图上标「（推断）」/「（可能回滚）」。 */
  inferred?: true
  /** 事件时间（epoch 毫秒）：判断「哪条证据更新」（P0-3）。没有时间戳的不参与。 */
  at?: number
}

/** 与内核一致，编号后只需单词边界，允许无标题、中文和标点。 */
const STEP_HEADING = /^####[ \t\f\r]+(\d+\.\d+)\b(.*)$/su
/** 托管派发沿用原规则，必须有空格分隔的非空标题。 */
const MANAGED_HEADING = /^####\s+(\d+\.\d+)\s+(.+?)\s*$/u

/** 步骤标题里的方括号标记（`[required · once]`、`[optional]`）不是标题的一部分。 */
const STEP_MARKER = /\s*`?\[[^\]]*\]`?\s*$/u

/** 解析 `workflow.md` 里的 `#### N.N 标题`。没有步骤时回空数组。 */
export function parseWorkflowSteps(
  markdown: string,
  purpose: 'display' | 'managed' = 'display',
): WorkflowStep[] {
  const steps: WorkflowStep[] = []
  const seen = new Set<string>()
  const heading = purpose === 'managed' ? MANAGED_HEADING : STEP_HEADING
  for (const line of markdown.split(/\r?\n/u)) {
    const match = heading.exec(line)
    if (match === null) continue
    const id = match[1] as string
    const title = (match[2] as string).replace(STEP_MARKER, '').trim()
    if ((purpose === 'managed' && !title) || seen.has(id)) continue
    seen.add(id)
    steps.push({ id, title })
  }
  return steps
}

/** 去掉 heredoc 内容：`cat > f <<'EOF' … EOF` 只留 `cat > f `。 */
function stripHeredocs(text: string): string {
  const kept: string[] = []
  let marker: string | null = null
  for (const line of text.split('\n')) {
    if (marker !== null) {
      if (line.trim() === marker) marker = null
      continue
    }
    const match = /<<-?\s*['"]?([A-Za-z_][A-Za-z0-9_]*)['"]?/u.exec(line)
    if (match === null) {
      kept.push(line)
      continue
    }
    marker = match[1] as string
    kept.push(line.slice(0, match.index))
  }
  return kept.join('\n')
}

/** 去掉引号内的内容：`echo "specrune task add-context"` 不算执行过。 */
function unquoted(text: string): string {
  return text.replace(/'(?:[^'\\]|\\.)*'/gu, "''").replace(/"(?:[^"\\]|\\.)*"/gu, '""')
}

/** 命令按 `&&` / `||` / `;` / `|` / 换行切段（清洗 heredoc 与引号后）。 */
export function commandSegments(text: string): string[] {
  return unquoted(stripHeredocs(text))
    .split(/&&|\|\||[;|\n]/u)
    .map((segment) => segment.trim())
    .filter((segment) => segment !== '')
}

/**
 * `--step` 的匹配：**必须同时有** `specrune context` 与 `--mode phase`，且 `specrune` 在命令段首
 * （见 {@link commandSegments}），否则 `echo "--step 2.1"` 或写文档的 heredoc 会误匹配。
 */
const STEP_COMMAND = /^specrune\s+context\b[^\n]*--mode\s+phase\b[^\n]*--step\s+(\d+(?:\.\d+)?)/u

/** 从一条命令原文里取 `--step`；不匹配回 `null`。 */
export function stepFromText(text: string): string | null {
  for (const segment of commandSegments(text)) {
    const match = STEP_COMMAND.exec(segment)
    if (match !== null) return match[1] as string
  }
  return null
}
