import { Asterisk, Bot, Box, Command, Pi } from 'lucide-react'
import type { Host } from '../../model'
import type { Host as ProjectHost } from './ProjectHostModel'
import css from './ClientMark.module.css'

const glyphs = { codex: Command, dsh: Bot, claude: Asterisk, opencode: Box, pi: Pi }

export function ClientMark({ host, size }: { host: Host | ProjectHost; size: number }) {
  const Icon = glyphs[host] ?? Box
  return (
    <svg
      className={css.mark}
      data-host={host}
      width={size}
      height={size}
      viewBox="0 0 44 44"
      aria-hidden="true"
    >
      <path
        fill="currentColor"
        fillOpacity=".12"
        d="M11 0h20l13 13v20q0 11-11 11H11Q0 44 0 33V11Q0 0 11 0Z"
      />
      <path fill="var(--fold)" d="M31 0v7q0 6 6 6h7Z" />
      <Icon x={8} y={10} size={26} />
    </svg>
  )
}
