import React from 'react'
import { PlanningExamples } from '../planning-examples'
import { ParkRecordCitation } from './citation'
import { ParkRecordDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Park record/Citation',
  component: ParkRecordCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="park-record" view="citation" View={ParkRecordCitation} Detail={ParkRecordDetail} />
)
