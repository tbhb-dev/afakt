import React from 'react'
import { ChangeCard } from './ChangeCard'
import { ObjectExamplesExamples as Examples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Change/Card',
  component: ChangeCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="change" layout="card" View={ChangeCard} />
)
