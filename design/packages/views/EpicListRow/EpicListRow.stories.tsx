import React from 'react'
import { CapabilityExamplesExamples as Examples } from '@afakt/fixtures'
import { EpicListRow } from './EpicListRow'
import { EpicDetail } from '../EpicDetail/EpicDetail'

export default {
  title: 'Platforms/Web/Views/Epic/List row',
  component: EpicListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="epic" view="list-row" states={['Planned', 'Accepted']}
    View={EpicListRow} Detail={EpicDetail} />
)
