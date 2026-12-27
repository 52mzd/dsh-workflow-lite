import { useState } from 'react'

/** View preferences are optional in temporary or storage-restricted WebViews. */
export function useProjectPreference(name: 'display' | 'details' | 'width') {
  const key = 'workflow-lite.projects.' + name
  const [value, setValue] = useState(() => {
    try {
      return localStorage.getItem(key) ?? ''
    } catch {
      return ''
    }
  })
  function save(next: string) {
    setValue(next)
    try {
      if (next) localStorage.setItem(key, next)
      else localStorage.removeItem(key)
    } catch {
      // Keep the in-memory preference for this page.
    }
  }
  return [value, save] as const
}
