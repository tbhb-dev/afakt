import React from 'react'
import { AlarmCard } from './card'
import { Examples } from '../object-examples'

export default {
  title: 'Platforms/Web/Views/Alarm/Card',
  component: AlarmCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="alarm" layout="card" View={AlarmCard} />
)
