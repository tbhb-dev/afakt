import React from 'react'
import { Detail, type ViewProps } from '../record-surfaces'
import './detail.css'

export function StandardDetail(props: ViewProps) {
  return <Detail {...props}
    kind="Standard"
    className="rs-standard-detail"
    labels={["Rule","Owner","Scope","Effective revision"]}
    action="Publish rule" role="standards owner"
  />
}
