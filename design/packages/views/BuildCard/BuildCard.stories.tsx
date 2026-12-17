import React from 'react'
import { BuildCard } from './BuildCard'
import { ObjectExamplesExamples as Examples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Build/Card',
  component: BuildCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="build" layout="card" View={BuildCard} />
)
