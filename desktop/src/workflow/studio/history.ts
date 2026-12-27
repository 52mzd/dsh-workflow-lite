import { useEffect, useState } from 'react'
import { invoke } from '../../shell'
import type { RelayHost } from '../../model'
import type { LiveRun, ManagedProgress } from './execution'

// Omit stage when opening the latest step. A session link targets its own stage.
export type RecordTarget = { report: string; stage?: number }
export type Entry = ManagedProgress & {
  id: string
  name: string
  host: RelayHost
  hosts?: RelayHost[]
  instance?: string
  status: string
  started: number
  updated: number
  model?: string
  waiting?: string
  error?: string
}

// Recent activity also includes failed launches and runs that can no longer be resumed.
export function useRunHistory(root: string, run?: LiveRun) {
  const [entries, setEntries] = useState<Entry[]>()
  const [error, setError] = useState('')
  const [retry, reload] = useState(0)
  // Each active run broadcasts its own text. Read the history index only at
  // lifecycle boundaries; never re-read every file for every output chunk.
  useEffect(() => {
    if (!root) return
    let disposed = false
    invoke<Entry[]>('studio_history', { root })
      .then((rows) => {
        if (!disposed) {
          setEntries(rows)
          setError('')
        }
      })
      .catch((err) => {
        if (!disposed) setError(String(err))
      })
    return () => {
      disposed = true
    }
  }, [root, run?.id, run?.state, retry])
  return {
    entries,
    error,
    retry: () => {
      setError('')
      reload((n) => n + 1)
    },
  }
}
