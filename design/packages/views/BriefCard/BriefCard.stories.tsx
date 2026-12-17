import React from 'react'
import { BriefCard } from './BriefCard'
import { ObjectExamplesExamples as Examples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Brief/Card',
  component: BriefCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="brief" layout="card" View={BriefCard} />
)
