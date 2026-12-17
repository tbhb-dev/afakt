import React from 'react'
import { PlanningExamplesPlanningExamples as PlanningExamples } from '@afakt/fixtures'
import { KeyResultListRow } from './KeyResultListRow'
import { KeyResultDetail } from '../KeyResultDetail/KeyResultDetail'

export default {
  title: 'Platforms/Web/Views/Key result/List row',
  component: KeyResultListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <PlanningExamples object="key-result" view="list-row" View={KeyResultListRow} Detail={KeyResultDetail} />
)
