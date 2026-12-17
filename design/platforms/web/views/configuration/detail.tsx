import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './detail.css'

export function ConfigurationDetail(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-configuration-detail"
      layout="detail"
      label="name"
      fields={["safe diff", "maintainer", "target", "revision digest"]}
      action="Preview update"
      role="maintainer"
    />
  )
}
