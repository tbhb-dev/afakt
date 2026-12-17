import React from 'react'
import { Examples } from '../capability-examples'
import { EpicDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Epic/Detail',
  component: EpicDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="epic" view="detail" states={['Planned', 'Accepted']}
    View={EpicDetail} Detail={EpicDetail} />
)
