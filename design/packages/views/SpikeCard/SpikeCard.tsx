import React from 'react'
import { Card, type RecordSurfacesViewProps as ViewProps } from '@afakt/ui'
import './SpikeCard.css'

export function SpikeCard(props: ViewProps) {
  return <Card {...props}
    kind="Spike"
    className="rs-spike-card"
    labels={["Experiment","Investigator"]}
  />
}
