import css from './StudioArtwork.module.css'

// The small mark and the header share the same tab, page and front flap.
// Reserve the brass bookmark for the current workspace in the directory.
function Folder({ marked }: { marked: boolean }) {
  return (
    <>
      <path fill="var(--ribbon)" d="M4 71V12Q4 2 14 2h27q5 0 9 4l7 7h48q11 0 11 11v47Z" />
      <path className={css.paper} d="M12 40V24q0-6 6-6l83-8q6-.5 6 6v24Z" />
      <path
        fill="var(--symbol-base)"
        className={marked ? undefined : css.face}
        d="M2 35Q1 25 12 25h96q11 0 10 10l-4 43q-1 10-11 10H17Q7 88 6 78Z"
      />
      {marked ? (
        <>
          <path fill="var(--brass)" d="M87 25h13v24l-6.5-5-6.5 5Z" />
          <path
            fill="var(--symbol-detail)"
            d="M33 46 80 41 69 48 39 53ZM40 57 80 52 69 59 46 64ZM47 68 77 64 66 71 53 75Z"
          />
        </>
      ) : (
        <path
          fill="var(--symbol-detail)"
          opacity=".82"
          d="M17 58 55 53 45 60 22 65ZM23 69 52 65 42 72 28 76Z"
        />
      )}
    </>
  )
}

export function FolderMark({
  current = false,
  className,
}: {
  current?: boolean
  className: string
}) {
  return (
    <span className={css.folder + ' ' + className} aria-hidden="true">
      <svg viewBox="0 0 120 90" fill="none">
        <Folder marked={current} />
      </svg>
    </span>
  )
}

// A common book cover helps the shortcut and the inspector read as one
// destination. Only the shortcut adds a check, since a task may still be open.
export function TaskBook() {
  return (
    <g transform="rotate(-8 30 32)">
      <rect x="10" y="7" width="40" height="50" rx="7" fill="var(--symbol-base)" />
      <path fill="var(--symbol-detail)" d="M17 47h30v7H17a3.5 3.5 0 0 1 0-7Z" />
      <path fill="var(--brass)" d="M35 7h8v14l-4-3-4 3Z" />
      <path fill="var(--symbol-detail)" d="M18 19h14l-2 3H18Zm0 7h20l-2 3H18Zm0 7h14l-2 3H18Z" />
    </g>
  )
}

function Scarf() {
  return (
    <>
      <path
        fill="var(--ribbon)"
        opacity=".28"
        d="M9 77C56 75 49 32 108 33 63 36 53 81 9 77Zm139 34c62 4 62-42 111-41-42 2-47 49-111 41Z"
      />
      <path
        className={css.fold}
        d="M24 100c34 9 43-43 96-31l44-5c46-36 53-8 88-31-16 27-47 13-76 48l-62 5c-37-12-62 32-90 14Z"
      />
      <path
        fill="var(--ribbon)"
        d="M154 79C202 24 229 61 258 45 234 70 201 45 160 96ZM11 92C43 94 65 38 117 60L111 79C65 55 44 114 11 92Z"
      />
      <path
        fill="var(--brass)"
        d="M52 19q1 9 10 10-9 1-10 10-1-9-10-10 9-1 10-10Zm162 66q1 12 12 13-11 1-12 13-1-12-12-13 11-1 12-13Z"
      />
      <path fill="var(--ribbon)" d="M36 38l1.5 4.5L42 44l-4.5 1.5L36 50l-1.5-4.5L30 44l4.5-1.5Z" />
    </>
  )
}

export function LibraryArt({
  kind,
  className,
}: {
  kind: 'current-project' | 'project' | 'task'
  className: string
}) {
  return (
    <svg className={className} viewBox="0 0 264 140" fill="none" aria-hidden="true">
      <Scarf />
      {kind !== 'task' ? (
        <g transform="translate(72 24) rotate(-8 60 45)">
          <Folder marked={kind === 'current-project'} />
        </g>
      ) : (
        <g transform="translate(75 9) scale(1.9)">
          <TaskBook />
        </g>
      )}
    </svg>
  )
}
