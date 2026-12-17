import React from 'react'
import { Detail, type ViewProps } from '../record-surfaces'
import './detail.css'

export function SpikeDetail(props: ViewProps) {
  return <Detail {...props}
    kind="Spike"
    className="rs-spike-detail"
    labels={["Experiment","Investigator","Result","Trial revision"]}
    action="Submit result" role="investigator or delegated agent"
  />
}
