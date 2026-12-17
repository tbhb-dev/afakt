import React from 'react'
import { AlarmCard } from './AlarmCard'
import { ObjectExamplesExamples as Examples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Alarm/Card',
  component: AlarmCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="alarm" layout="card" View={AlarmCard} />
)
