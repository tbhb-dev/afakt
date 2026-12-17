import React from 'react'
import { BuildCitation } from './BuildCitation'
import { ObjectExamplesExamples as Examples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Build/Citation',
  component: BuildCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="build" layout="citation" View={BuildCitation} />
)
