import React, { useState } from 'react'
import { LayoutIcon } from '@radix-ui/react-icons'
import './session-window.css'

export function SessionWindow({ title, tools, sidebarContent, children }: React.PropsWithChildren<{
  sidebarContent?: React.ReactNode
  title: string
  tools: React.ReactNode
}>) {
  const [sidebar, show] = useState(true)
  return <div className="session-window">
    <header>
      <span className="window-controls" aria-hidden><i /><i /><i /></span>
      <button aria-label="Toggle sidebar" aria-expanded={sidebar} onClick={() => show(!sidebar)}><LayoutIcon /></button>
      <h1>{title}</h1>
      {tools}
    </header>
    <div className="window-content">
      {sidebar && sidebarContent !== false && <nav aria-label="Sidebar">
        {sidebarContent ?? <>
          <strong>Intent</strong>
          <details open>
            <summary>Sessions</summary>
            <div aria-current="page">{title}</div>
          </details>
        </>}
      </nav>}
      {children}
    </div>
  </div>
}
