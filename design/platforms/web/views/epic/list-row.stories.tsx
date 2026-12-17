import React from 'react'
import { Examples } from '../capability-examples'
import { EpicListRow } from './list-row'
import { EpicDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Epic/List row',
  component: EpicListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="epic" view="list-row" states={['Planned', 'Accepted']}
    View={EpicListRow} Detail={EpicDetail} />
)
