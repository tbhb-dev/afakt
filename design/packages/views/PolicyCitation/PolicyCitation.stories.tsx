import React from 'react'
import { PlanningExamplesPlanningExamples as PlanningExamples } from '@afakt/fixtures'
import { PolicyCitation } from './PolicyCitation'
import { PolicyDetail } from '../PolicyDetail/PolicyDetail'

export default {
  title: 'Platforms/Web/Views/Policy/Citation',
  component: PolicyCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="policy" view="citation" View={PolicyCitation} Detail={PolicyDetail} />
)
