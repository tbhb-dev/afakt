import React from 'react'
import { ListRow, type ViewProps } from '../record-surfaces'
import './list-row.css'

export function SpikeListRow(props: ViewProps) {
  return <ListRow {...props}
    kind="Spike"
    className="rs-spike-list-row"
    labels={["Hypothesis","Experiment","Result","Trial revision"]}
  />
}
