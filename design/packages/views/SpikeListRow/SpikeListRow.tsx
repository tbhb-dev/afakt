import React from 'react'
import { ListRow, type RecordSurfacesViewProps as ViewProps } from '@afakt/ui'
import './SpikeListRow.css'

export function SpikeListRow(props: ViewProps) {
  return <ListRow {...props}
    kind="Spike"
    className="rs-spike-list-row"
    labels={["Hypothesis","Experiment","Result","Trial revision"]}
  />
}
