import React, { useEffect, useRef } from 'react'
import { LogViewer, type LogLine } from '../../components/log-viewer'

export function RunLog({ lines, failed, live, error }: {
  lines: LogLine[]
  failed?: boolean
  live?: boolean
  error?: string
}) {
  const panel = useRef<HTMLDivElement>(null)
  useEffect(() => {
    // Keep explicit line links. The viewer exposes its jump through the toolbar.
    if (!failed || /^#L[1-9]\d*$/.test(location.hash)) return
    const buttons = panel.current?.querySelectorAll('button')
    Array.from(buttons ?? []).find(button => button.textContent === 'First error')?.click()
  }, [failed])
  return <div ref={panel}>
    <LogViewer key={String(live)} lines={lines} initialFollow={live} error={error} />
  </div>
}
