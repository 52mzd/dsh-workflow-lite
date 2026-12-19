import '@xyflow/react/dist/base.css'
import { memo, useLayoutEffect, useMemo } from 'react'
import { attachDownload } from '../../../src/client/app/download'
import { PAGE_PLACE } from '../../../src/client/app/viewPlace'
import { type T, zh } from '../../../src/client/i18n'
import { WorkflowView } from '../../../src/client/ui/shell/WorkflowView'
import { studioHost, type StudioProps } from './StudioHost'

export type { StudioLaunch, StudioProps } from './StudioHost'

const t: T = (key) => zh[key]
const Editor = memo(WorkflowView)

// Each trusted workspace owns a separate editor. Keep it mounted across tab
// changes so unsaved edits, history, and the viewport survive client activity.
export default function Studio(props: StudioProps) {
  const { root, active } = props
  const host = useMemo(() => studioHost(props), [root])
  useLayoutEffect(() => host.update(props))
  useLayoutEffect(() => attachDownload(host.download), [host])
  return (
    <div
      className="original-studio"
      hidden={!active}
      style={{ width: '100%', height: '100%', minHeight: 0 }}
    >
      <Editor
        key={root}
        t={t}
        place={PAGE_PLACE}
        rpc={host.rpc}
        sessions={host.sessions}
        desktop={host.desktop}
      />
    </div>
  )
}
