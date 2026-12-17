import React from 'react'
import { ObjectView, type ObjectViewViewProps as ViewProps } from '@afakt/ui'
import './ComponentSessionPanelEntry.css'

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
