import React from 'react'
import { Examples } from '../capability-examples'
import { ImprovementDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Improvement/Detail',
  component: ImprovementDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="improvement" view="detail" states={['Nominated', 'Verified']}
    View={ImprovementDetail} Detail={ImprovementDetail} />
)
