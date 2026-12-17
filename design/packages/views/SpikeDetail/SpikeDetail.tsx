import React from 'react'
import { Detail, type RecordSurfacesViewProps as ViewProps } from '@afakt/ui'
import './SpikeDetail.css'

export function SpikeDetail(props: ViewProps) {
  return <Detail {...props}
    kind="Spike"
    className="rs-spike-detail"
    labels={["Experiment","Investigator","Result","Trial revision"]}
    action="Submit result" role="investigator or delegated agent"
  />
}
