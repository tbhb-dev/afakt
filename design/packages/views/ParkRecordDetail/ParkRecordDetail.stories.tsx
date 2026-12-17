import React from 'react'
import { PlanningExamplesPlanningExamples as PlanningExamples } from '@afakt/fixtures'
import { ParkRecordDetail } from './ParkRecordDetail'

export default {
  title: 'Platforms/Web/Views/Park record/Detail',
  component: ParkRecordDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="park-record" view="detail" View={ParkRecordDetail} Detail={ParkRecordDetail} />
)
