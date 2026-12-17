import React from 'react'
import { PlanningExamplesPlanningExamples as PlanningExamples } from '@afakt/fixtures'
import { PolicyDetail } from './PolicyDetail'

export default {
  title: 'Platforms/Web/Views/Policy/Detail',
  component: PolicyDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="policy" view="detail" View={PolicyDetail} Detail={PolicyDetail} />
)
