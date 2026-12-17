import React from 'react'
import { ChangeCitation } from './ChangeCitation'
import { ObjectExamplesExamples as Examples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Change/Citation',
  component: ChangeCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="change" layout="citation" View={ChangeCitation} />
)
