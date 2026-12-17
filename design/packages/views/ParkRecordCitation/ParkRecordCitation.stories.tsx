import React from 'react'
import { PlanningExamplesPlanningExamples as PlanningExamples } from '@afakt/fixtures'
import { ParkRecordCitation } from './ParkRecordCitation'
import { ParkRecordDetail } from '../ParkRecordDetail/ParkRecordDetail'

export default {
  title: 'Platforms/Web/Views/Park record/Citation',
  component: ParkRecordCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="park-record" view="citation" View={ParkRecordCitation} Detail={ParkRecordDetail} />
)
