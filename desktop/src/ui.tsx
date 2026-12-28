import type { ButtonHTMLAttributes } from 'react'
import { Bot, Box, CircleHelp, Command, Pi, type LucideIcon } from 'lucide-react'
import { isRelayHost, names } from './model'

const clientIcons = { codex: Command, dsh: Bot, opencode: Box, pi: Pi }
export const clientIcon = (host: string) => (isRelayHost(host) ? clientIcons[host] : CircleHelp)
export function Agent({ host }: { host: string }) {
  const Icon = clientIcon(host)
  return (
    <span className={'agent ' + host}>
      <Icon size={14} strokeWidth={2} />
      {names[host] || host}
    </span>
  )
}
export function IconButton({
  icon: Icon,
  title,
  className = '',
  ...rest
}: ButtonHTMLAttributes<HTMLButtonElement> & { icon: LucideIcon; title: string }) {
  return (
    <button
      type="button"
      title={title}
      aria-label={title}
      className={'icon ' + className}
      {...rest}
    >
      <Icon size={17} />
    </button>
  )
}
