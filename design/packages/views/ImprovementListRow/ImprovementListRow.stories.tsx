import React from 'react'
import { CapabilityExamplesExamples as Examples } from '@afakt/fixtures'
import { ImprovementListRow } from './ImprovementListRow'
import { ImprovementDetail } from '../ImprovementDetail/ImprovementDetail'

export default {
  title: 'Platforms/Web/Views/Improvement/List row',
  component: ImprovementListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="improvement" view="list-row" states={['Nominated', 'Verified']}
    View={ImprovementListRow} Detail={ImprovementDetail} />
)
