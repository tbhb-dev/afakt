import React from 'react'
import { AlarmCitation } from './citation'
import { Examples } from '../object-examples'

export default {
  title: 'Platforms/Web/Views/Alarm/Citation',
  component: AlarmCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="alarm" layout="citation" View={AlarmCitation} />
)
