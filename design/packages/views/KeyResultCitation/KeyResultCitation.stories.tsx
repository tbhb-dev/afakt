import React from 'react'
import { PlanningExamplesPlanningExamples as PlanningExamples } from '@afakt/fixtures'
import { KeyResultCitation } from './KeyResultCitation'
import { KeyResultDetail } from '../KeyResultDetail/KeyResultDetail'

export default {
  title: 'Platforms/Web/Views/Key result/Citation',
  component: KeyResultCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="key-result" view="citation" View={KeyResultCitation} Detail={KeyResultDetail} />
)
