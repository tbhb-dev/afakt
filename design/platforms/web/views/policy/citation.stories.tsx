import React from 'react'
import { PlanningExamples } from '../planning-examples'
import { PolicyCitation } from './citation'
import { PolicyDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Policy/Citation',
  component: PolicyCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="policy" view="citation" View={PolicyCitation} Detail={PolicyDetail} />
)
