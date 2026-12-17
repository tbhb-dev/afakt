import React from 'react'
import { PlanningExamplesPlanningExamples as PlanningExamples } from '@afakt/fixtures'
import { KeyResultDetail } from './KeyResultDetail'

export default {
  title: 'Platforms/Web/Views/Key result/Detail',
  component: KeyResultDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="key-result" view="detail" View={KeyResultDetail} Detail={KeyResultDetail} />
)
