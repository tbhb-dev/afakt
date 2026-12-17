import React from 'react'
import { PlanningExamples } from '../planning-examples'
import { KeyResultListRow } from './list-row'
import { KeyResultDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Key result/List row',
  component: KeyResultListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="key-result" view="list-row" View={KeyResultListRow} Detail={KeyResultDetail} />
)
