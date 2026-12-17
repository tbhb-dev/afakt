import React from 'react'
import { PlanningExamples } from '../planning-examples'
import { KeyResultDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Key result/Detail',
  component: KeyResultDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="key-result" view="detail" View={KeyResultDetail} Detail={KeyResultDetail} />
)
