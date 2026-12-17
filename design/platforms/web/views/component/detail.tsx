import React from 'react'
import { ObjectView, type ViewProps } from '../object-view'
import './detail.css'

export function ComponentDetail(props: ViewProps) {
  return (
    <ObjectView
      {...props}
      className="ov-component-detail"
      layout="detail"
      label="name"
      fields={["manifest path", "maintainer", "version", "manifest revision"]}
      action="Update manifest"
      role="maintainer"
    />
  )
}
