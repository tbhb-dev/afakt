import React from 'react'
import { PlanningExamplesPlanningExamples as PlanningExamples } from '@afakt/fixtures'
import { ParkRecordCard } from './ParkRecordCard'
import { ParkRecordDetail } from '../ParkRecordDetail/ParkRecordDetail'

export default {
  title: 'Platforms/Web/Views/Park record/Card',
  component: ParkRecordCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="park-record" view="card" View={ParkRecordCard} Detail={ParkRecordDetail} />
)
