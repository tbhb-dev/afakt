import React from 'react'
import { CheckRunCard } from './CheckRunCard'
import { ObjectExamplesExamples as Examples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Check run/Card',
  component: CheckRunCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="check-run" layout="card" View={CheckRunCard} />
)
