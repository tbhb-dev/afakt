import React from 'react'
import { AlarmDetail } from './AlarmDetail'
import { ObjectExamplesExamples as Examples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Alarm/Detail',
  component: AlarmDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="alarm" layout="detail" View={AlarmDetail} />
)
