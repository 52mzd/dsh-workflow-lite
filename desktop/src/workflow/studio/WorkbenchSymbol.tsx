import { TaskBook } from './StudioArtwork'
import css from './WorkbenchHome.module.css'

// The ribbon, brass fasteners and ivory hair clips recur across the three
// shortcuts. All geometry is local to the SVG, including the negative space.
const arrow =
  'M4 39C6 16 22 9 41 13L40 6q0-2 2-1l16 14q2 2-1 3L39 29q-2 1-1-2l2-5C24 17 12 24 4 39Z'
const layer = 'm5 29 23 12q4 2 8 0l23-12v2.5q0 2-2.5 3.5l-22 12q-2.5 1.3-5 0l-22-12Q5 33.5 5 31.5Z'
const symbols = {
  studio: (
    <>
      <path fill="var(--symbol-base)" d={layer} transform="translate(0 10)" />
      <path fill="var(--ribbon)" d={layer} />
      <path
        fill="var(--symbol-base)"
        d="M6.8 19.6 29.4 7.4q2.6-1.4 5.2 0l22.6 12.2q4 2.3 0 4.6L34.6 36.4q-2.6 1.4-5.2 0L6.8 24.2q-4-2.3 0-4.6Z"
      />
      <path
        d="m19 22 13-7 13 7-13 7Z"
        stroke="var(--symbol-detail)"
        strokeWidth="2"
        strokeLinejoin="round"
      />
      <circle cx="19" cy="22" r="3.4" fill="var(--symbol-detail)" />
      <circle cx="45" cy="22" r="3.4" fill="var(--symbol-detail)" />
      <circle cx="32" cy="15" r="4.2" fill="var(--brass)" />
    </>
  ),
  relay: (
    <>
      <path fill="var(--ribbon)" d={arrow} />
      <path fill="var(--symbol-base)" d={arrow} transform="rotate(180 32 32)" />
      <path
        fill="var(--brass)"
        d="M32 24.5Q33.5 30.5 39.5 32Q33.5 33.5 32 39.5Q30.5 33.5 24.5 32Q30.5 30.5 32 24.5Z"
      />
    </>
  ),
  tasks: (
    <>
      <TaskBook />
      <circle cx="46" cy="44" r="14" fill="var(--ribbon)" stroke="var(--panel)" strokeWidth="2.5" />
      <path
        d="m40 44 4 4 8-9"
        stroke="var(--symbol-detail)"
        strokeWidth="3.3"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </>
  ),
}

export function WorkbenchSymbol({ kind }: { kind: keyof typeof symbols }) {
  return (
    <svg viewBox="0 0 64 64" className={css.symbol} fill="none" aria-hidden="true">
      {symbols[kind]}
    </svg>
  )
}
