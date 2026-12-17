import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './DesignSessionPanelEntry.css'

export function DesignSessionPanelEntry(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-design-session-panel-entry"
      layout="session-panel-entry"
      label="title"
      fields={["approach", "author"]}
    />
  )
}
