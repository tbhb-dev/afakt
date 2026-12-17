import React from 'react'
import { Examples } from '../capability-examples'
import { ImprovementListRow } from './list-row'
import { ImprovementDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Improvement/List row',
  component: ImprovementListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="improvement" view="list-row" states={['Nominated', 'Verified']}
    View={ImprovementListRow} Detail={ImprovementDetail} />
)
