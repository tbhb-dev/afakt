import React from 'react'
import { Card, type ViewProps } from '../record-surfaces'
import './card.css'

export function SpikeCard(props: ViewProps) {
  return <Card {...props}
    kind="Spike"
    className="rs-spike-card"
    labels={["Experiment","Investigator"]}
  />
}
