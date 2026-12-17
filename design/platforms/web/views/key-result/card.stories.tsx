import React from 'react'
import { PlanningExamples } from '../planning-examples'
import { KeyResultCard } from './card'
import { KeyResultDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Key result/Card',
  component: KeyResultCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="key-result" view="card" View={KeyResultCard} Detail={KeyResultDetail} />
)
