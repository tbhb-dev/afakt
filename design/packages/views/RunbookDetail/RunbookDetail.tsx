import React from 'react'
import { Detail, type RecordSurfacesViewProps as ViewProps } from '@afakt/ui'
import './RunbookDetail.css'

export function RunbookDetail(props: ViewProps) {
  return <Detail {...props}
    kind="Runbook"
    className="rs-runbook-detail"
    labels={["Entry condition","Maintainer","Verification","Last rehearsal"]}
    action="Record rehearsal" role="maintainer"
  />
}
