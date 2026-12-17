import React from 'react'
import { Detail, type RecordSurfacesViewProps as ViewProps } from '@afakt/ui'
import './StandardDetail.css'

export function StandardDetail(props: ViewProps) {
  return <Detail {...props}
    kind="Standard"
    className="rs-standard-detail"
    labels={["Rule","Owner","Scope","Effective revision"]}
    action="Publish rule" role="standards owner"
  />
}
