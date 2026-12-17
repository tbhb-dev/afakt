import React from 'react'
import { PlanningExamples } from '../planning-examples'
import { PlanDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Plan/Detail',
  component: PlanDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="plan" view="detail" View={PlanDetail} Detail={PlanDetail} />
)
