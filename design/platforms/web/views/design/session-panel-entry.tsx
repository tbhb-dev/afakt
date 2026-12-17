import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './session-panel-entry.css'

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
