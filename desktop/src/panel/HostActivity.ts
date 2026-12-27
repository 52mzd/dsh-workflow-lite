// Diagnostics cross the native bridge already filtered. Keep a second, bounded
// boundary here so transport failures and copied text follow the same rules.
export type HostSource = 'local' | 'online'
export interface Activity {
  target: string
  source: HostSource
  action: string
  result: '成功' | '失败' | '超时' | '已取消' | '不可用'
  detail: string
}
export type RecordActivity = (activity: Activity) => void
export type ActivityEntry = Activity & { time: string }
export const activityLimit = 40

export function diagnostic(value: unknown, limit = 1800) {
  const text = (value instanceof Error ? value.message : String(value ?? ''))
    .replace(/\x1b\[[0-?]*[ -/]*[@-~]/g, '')
    .replace(/[\x00-\x08\x0b-\x1f\x7f-\x9f\u202a-\u202e\u2066-\u2069]/g, '')
    .replace(/(?:https?|git\+https?|ssh):\/\/[^\s"<>]+/gi, '[链接]')
    .replace(
      /(?:authorization|proxy-authorization|cookie|set-cookie)["']?\s*[:=][^\n]*/gi,
      '[凭据]',
    )
    .replace(/\b(?:bearer|basic)\s+\S+/gi, '[凭据]')
    .replace(
      /(?:token|secret|password|passwd|api[_-]?key|_auth|credential)[\w.-]{0,64}["']?\s*[:=][^\n]*/gi,
      '[凭据]',
    )
    .replace(
      /--(?:token|password|passwd|secret|api[_-]?key|_auth|credential)\s+(?:"(?:\\.|[^"\\\n])*"?|'(?:\\.|[^'\\\n])*'?|\\.|[^\s"'\\])+/gi,
      '[凭据]',
    )
    .replace(/\b(?:sk-|gh[pousr]_|github_pat_|npm_)[a-zA-Z0-9_-]{12,}/g, '[凭据]')
    .replace(/(?:[a-z]:)?[\\/](?:Users|home)[\\/][^\\/\r\n"']+/gi, '~')
    .trim()
  return text.length <= limit ? text : text.slice(0, limit) + '…'
}

export function failureResult(detail: string): Activity['result'] {
  if (/^(?:操作)?已取消(?:安装|移除|卸载)?。?$/.test(detail)) return '已取消'
  return /超时|timed?\s*out|deadline exceeded/i.test(detail) ? '超时' : '失败'
}

export function appendActivity(previous: ActivityEntry[], item: Activity, root: string) {
  const time = new Date().toLocaleTimeString('zh-CN', { hour12: false })
  const target = diagnostic(item.target, 160)
  // Previews intentionally show the file plan. The shareable activity log
  // must not carry a project path or an arbitrary working directory.
  const display =
    root && !/^(?:[A-Z]:)?[\\/]$/i.test(root)
      ? item.detail.replaceAll(root, '当前项目')
      : item.detail
  const detail = diagnostic(display, 6400)
    .replace(
      /(^|[\s"'(（:：=])(?:[A-Za-z]:[\\/]|\\\\|~[\\/]|\/(?!hooks(?=\s|$|[，。])))[^\r\n"'）)，。]*/gm,
      '$1[本地路径]',
    )
    .replace(
      /^[ \t]*\[本地路径\](?:\r?\n[ \t]*\[本地路径\])+$/gm,
      (lines) => '[已隐藏 ' + lines.split('\n').length + ' 个本地路径]',
    )
  const summary = detail.length <= 1800 ? detail : detail.slice(0, 1800) + '…'
  return [{ ...item, target, detail: summary, time }, ...previous.slice(0, activityLimit - 1)]
}

export function activityText(entry: ActivityEntry) {
  const { time, target, source, action, result, detail } = entry
  return (
    [time, target, source === 'online' ? '在线' : '本地', action, result].join(' · ') +
    '\n' +
    detail
  )
}

export function versionText(version?: string) {
  if (typeof version !== 'string' || version.length > 80) return '版本未知'
  const match = version.match(
    /^(?:0|[1-9]\d*)(?:\.(?:0|[1-9]\d*)){2}(?:-([a-z\d-]+(?:\.[a-z\d-]+)*))?(?:\+[a-z\d-]+(?:\.[a-z\d-]+)*)?$/i,
  )
  return match && !match[1]?.split('.').some((id) => /^0\d+$/.test(id)) ? version : '版本未知'
}

// Only reads may expire in the UI. Writes must retain the native lock until
// the client actually finishes, even with a long confirmation prompt.
export async function readStatus<T>(request: Promise<T>) {
  let timer: ReturnType<typeof setTimeout> | undefined
  try {
    return await Promise.race([
      request,
      new Promise<never>((_, reject) => {
        timer = setTimeout(() => reject(Error('本地检查超时，请重试。')), 20000)
      }),
    ])
  } finally {
    clearTimeout(timer)
  }
}
