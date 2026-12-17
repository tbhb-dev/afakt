import React from 'react'
import { AlarmCitation } from './AlarmCitation'
import { ObjectExamplesExamples as Examples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Alarm/Citation',
  component: AlarmCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="alarm" layout="citation" View={AlarmCitation} />
)
