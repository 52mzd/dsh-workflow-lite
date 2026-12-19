import * as React from 'react'
import { createPanel } from 'virtual:specrune-panel'
import primitives from './Primitives'
import { panelFetch } from './bridge'
import { Empty } from '../ui'
import { FolderGit2 } from 'lucide-react'
import './panel.css'

type Props = {
  root: string
  available: boolean
  setup: () => void
  open: (dir: string, id?: string) => Promise<void>
  activate: (dir: string) => Promise<void>
  changed: () => Promise<void>
}
class Boundary extends React.Component<{ children: React.ReactNode }> {
  state = { message: '' }
  static getDerivedStateFromError(error: unknown) {
    return { message: String(error) }
  }
  render() {
    return this.state.message ? (
      <Empty title="项目面板加载失败" icon={FolderGit2}>
        <p>{this.state.message}</p>
      </Empty>
    ) : (
      this.props.children
    )
  }
}

export default function ProjectPanel(props: Props) {
  const current = React.useRef(props)
  current.current = props
  const Panel = React.useMemo(
    () =>
      createPanel(
        React,
        primitives,
        panelFetch(props.root, () => current.current.changed()),
        {
          activate: (dir) => current.current.activate(dir),
          open: (dir, id) => current.current.open(dir, id),
        },
      ),
    [props.root],
  )
  if (!props.available)
    return (
      <Empty icon={FolderGit2} title="项目面板需要 Node.js">
        <p>在设置中选择 Node.js 22.15 或更新版本，建议使用 Node.js 24。</p>
        <button className="secondary" onClick={props.setup}>
          打开设置
        </button>
      </Empty>
    )
  return (
    <div className="wl-panel">
      <Boundary>
        <Panel />
      </Boundary>
    </div>
  )
}
