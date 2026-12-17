import React from 'react'
import { Detail, type ViewProps } from '../record-surfaces'
import './detail.css'

export function RunbookDetail(props: ViewProps) {
  return <Detail {...props}
    kind="Runbook"
    className="rs-runbook-detail"
    labels={["Entry condition","Maintainer","Verification","Last rehearsal"]}
    action="Record rehearsal" role="maintainer"
  />
}
