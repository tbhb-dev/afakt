import React from 'react'
import { PlanningExamples } from '../planning-examples'
import { KeyResultCitation } from './citation'
import { KeyResultDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Key result/Citation',
  component: KeyResultCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="key-result" view="citation" View={KeyResultCitation} Detail={KeyResultDetail} />
)
