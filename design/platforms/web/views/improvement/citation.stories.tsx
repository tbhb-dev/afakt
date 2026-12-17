import React from 'react'
import { Examples } from '../capability-examples'
import { ImprovementCitation } from './citation'
import { ImprovementDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Improvement/Citation',
  component: ImprovementCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="improvement" view="citation" states={['Nominated', 'Verified']}
    View={ImprovementCitation} Detail={ImprovementDetail} />
)
