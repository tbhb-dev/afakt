import React from 'react'
import { PlanningExamples } from '../planning-examples'
import { PolicyDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Policy/Detail',
  component: PolicyDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="policy" view="detail" View={PolicyDetail} Detail={PolicyDetail} />
)
