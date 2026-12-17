import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './session-panel-entry.css'

export function ComponentSessionPanelEntry(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-component-session-panel-entry"
      layout="session-panel-entry"
      label="name"
      fields={["manifest path", "maintainer"]}
    />
  )
}
