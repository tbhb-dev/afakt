import React from 'react'
import { PlanningExamplesPlanningExamples as PlanningExamples } from '@afakt/fixtures'
import { KeyResultCard } from './KeyResultCard'
import { KeyResultDetail } from '../KeyResultDetail/KeyResultDetail'

export default {
  title: 'Platforms/Web/Views/Key result/Card',
  component: KeyResultCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="key-result" view="card" View={KeyResultCard} Detail={KeyResultDetail} />
)
