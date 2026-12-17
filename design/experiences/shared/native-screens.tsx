import React, { useState } from 'react'
import { LayoutIcon, ReaderIcon } from '@radix-ui/react-icons'
import { Button } from '../../components/button'
import { MacWindow } from '../../platforms/macos/stories/window'
import { Preview } from '../../platforms/ios/stories/preview'
import '../factory/screens/native-review.css'
import '../../_lib/disabled.css'
import { useScreenNotice } from '../../_lib/screen-state'

type Screen = { content: React.ReactNode; inspector: React.ReactNode }

export function NativeScreens({ phone, large, layer, start, screens }: {
  phone?: boolean
  large?: boolean
  layer: string
  start: string
  screens: Record<string, Screen>
}) {
  const [current, navigate] = useState(start)
  const [sidebar, showSidebar] = useState(true)
  const [inspect, showInspector] = useState(!phone)
  const destinations = Object.keys(screens)
  const notice = useScreenNotice(current)
  const screen = notice ? { content: notice, inspector: <p>{current} · No data available.</p> } : screens[current]
  if (phone) return <Preview page="shell">
    <div className="phone-review" data-large={large}>
      <section key={current} hidden={inspect}>
        {screen ? <>
          <div className="ios-tools">
            <Button onClick={() => navigate('')}>‹ {layer}</Button>
            <Button onClick={() => showInspector(true)}>Details</Button>
          </div>
          {screen.content}
        </> : <>
          <h1>{layer}</h1>
          {destinations.map(name => <p key={name}><Button onClick={() => navigate(name)}>{name}</Button></p>)}
        </>}
      </section>
      {inspect && <section role="dialog" aria-label={current} onKeyDown={event => {
        if (event.key === 'Escape') showInspector(false)
      }}>
        <div className="ios-tools"><Button autoFocus onClick={() => showInspector(false)}>Done</Button></div>
        {screen.inspector}
      </section>}
    </div>
  </Preview>

  return <MacWindow size="wide">
    <div className="row mac-bar">
      <Button aria-label="Toggle sidebar" aria-pressed={sidebar} onClick={() => showSidebar(!sidebar)}><LayoutIcon /></Button>
      <strong>{layer} / {current}</strong>
      <Button aria-label="Inspector" aria-pressed={inspect} onClick={() => showInspector(!inspect)}><ReaderIcon /></Button>
    </div>
    <div className="mac-scroll" key={current}>
      <div className="mac-panes">
        {sidebar && <aside className="mac-source" aria-label={layer}>
          <div className="eyebrow">{layer}</div>
          {destinations.map(name => <button key={name} aria-current={current === name ? 'page' : undefined}
            onClick={() => navigate(name)}>{name}</button>)}
        </aside>}
        <div className="mac-body">
          <div className="mac-split">
            <div className="mac-detail">{screen.content}</div>
            {inspect && <aside className="mac-panel">
              <div className="eyebrow">Inspector</div>
              {screen.inspector}
            </aside>}
          </div>
        </div>
      </div>
    </div>
  </MacWindow>
}
