import React from 'react'
import { Incidents } from '@afakt/fixtures'
export default {
  tags: ['draft'],
  title: 'Patterns/Alarms',
  parameters: { layout: 'fullscreen' },
}
export const AlarmFlood = () => <Incidents />
export const ReturnBeforeRecognition = () => <Incidents returned />
export const Latched = () => <Incidents latched />
