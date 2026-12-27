import { memo, useEffect, useReducer, useState } from 'react'
import { invoke } from '../../shell'
import type { Project } from '../../projects/catalog'
import { validTimestamp, type ProjectTimes } from '../../projects/order'
import css from './Library.module.css'

type Field = keyof ProjectTimes[string]
interface Snapshot {
  catalog: Project[]
  field: Field
  revision: number
  times: ProjectTimes
}

// The host chooses the paths. Flipping the direction, searching and previewing
// reuse the same dates. A refresh keeps them visible until the new scan finishes.
export function useProjectTimes(catalog: Project[] | undefined, field?: Field) {
  const [snapshot, setSnapshot] = useState<Snapshot>()
  const [revision, refresh] = useReducer((n: number) => n + 1, 0)
  useEffect(() => {
    if (field !== 'modified') return
    window.addEventListener('focus', refresh)
    return () => window.removeEventListener('focus', refresh)
  }, [field])

  useEffect(() => {
    if (!catalog?.length || !field) {
      setSnapshot(undefined)
      return
    }
    let pending = true
    invoke<ProjectTimes>('project_times', { field })
      .catch(() => ({}))
      .then((times) => {
        if (!pending) return
        pending = false
        setSnapshot({ catalog, field, revision, times: times ?? {} })
      })
    return () => {
      if (!pending) return
      pending = false
      void invoke('cancel_project_times').catch(() => {})
    }
  }, [catalog, field, revision])
  const current =
    snapshot && snapshot.catalog === catalog && snapshot.field === field ? snapshot : undefined
  const loading = !!catalog?.length && !!field && current?.revision !== revision
  return { times: current?.times, loading, refresh }
}

const localDate = new Intl.DateTimeFormat('zh-CN', {
  year: 'numeric',
  month: '2-digit',
  day: '2-digit',
  hour: '2-digit',
  minute: '2-digit',
  hourCycle: 'h23',
})

export const ProjectDate = memo(function ProjectDate({
  field,
  value,
}: {
  field: Field
  value?: number
}) {
  if (!validTimestamp(value)) return <span className={css.projectDate}>—</span>
  const formatted = localDate.format(value)
  return (
    <time
      className={css.projectDate}
      dateTime={new Date(value).toISOString()}
      aria-label={(field === 'created' ? '创建时间 ' : '修改时间 ') + formatted}
    >
      {formatted}
    </time>
  )
})
