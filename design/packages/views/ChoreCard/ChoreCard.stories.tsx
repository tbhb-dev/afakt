import React from 'react'
import { ChoreCard } from './ChoreCard'
import { ObjectExamplesExamples as Examples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Chore/Card',
  component: ChoreCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="chore" layout="card" View={ChoreCard} />
)
