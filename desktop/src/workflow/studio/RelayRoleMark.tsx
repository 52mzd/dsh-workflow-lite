import type { ReactNode } from 'react'
import type { Role } from '../../model'
import { SwapNode } from '../motion'
import css from './Relay.module.css'

const marks: Record<Role, ReactNode> = {
  research: (
    <>
      <path stroke="var(--ribbon)" strokeWidth="9" d="m31 31 10 10" />
      <circle cx="20" cy="20" r="17" fill="var(--symbol-base)" />
      <circle cx="20" cy="20" r="12.5" fill="var(--symbol-detail)" />
      <path fill="var(--brass)" d="M20 10Q21 19 30 20Q21 21 20 30Q19 21 10 20Q19 19 20 10Z" />
      <path stroke="var(--brass)" strokeWidth="3" d="m32 38 6-6" />
    </>
  ),
  implement: (
    <>
      <rect x="3" y="7" width="42" height="34" rx="6" fill="var(--symbol-base)" />
      <path fill="var(--ribbon)" d="M3 16v-3a6 6 0 0 1 6-6h30a6 6 0 0 1 6 6v3Z" />
      <path stroke="var(--symbol-detail)" strokeWidth="3" d="M10 11.5h1m5 0h1m5 0h1" />
      <path stroke="var(--symbol-detail)" strokeWidth="3.5" d="m16 23-6 5 6 5m16-10 6 5-6 5" />
      <path stroke="var(--brass)" strokeWidth="3.5" d="m26 21-4 14" />
    </>
  ),
  check: (
    <g transform="rotate(-7 24 24)">
      <rect x="7" y="6" width="34" height="39" rx="6" fill="var(--ribbon)" />
      <rect x="11" y="10" width="26" height="31" rx="2" fill="var(--symbol-base)" />
      <path fill="var(--brass)" d="M17 6h3a4 4 0 0 1 8 0h3a2 2 0 0 1 2 2v5H15V8a2 2 0 0 1 2-2Z" />
      <path stroke="var(--symbol-detail)" strokeWidth="4" d="m16.5 26 5 5 10-11" />
    </g>
  ),
}

export function RelayRoleMark({ role }: { role: Role }) {
  return (
    <SwapNode
      id={role}
      render={(id) => (
        <svg
          className={css.roleMark}
          viewBox="0 0 48 48"
          fill="none"
          strokeLinecap="round"
          strokeLinejoin="round"
          aria-hidden="true"
        >
          {marks[id as Role]}
        </svg>
      )}
    />
  )
}
