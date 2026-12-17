import React from 'react'
import { PlanningExamples } from '../planning-examples'
import { PolicyCard } from './card'
import { PolicyDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Policy/Card',
  component: PolicyCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="policy" view="card" View={PolicyCard} Detail={PolicyDetail} />
)
