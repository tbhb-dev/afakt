import React from 'react'
import { Examples } from '../capability-examples'
import { InitiativeCitation } from './citation'
import { InitiativeDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Initiative/Citation',
  component: InitiativeCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="initiative" view="citation" states={['Proposed', 'Achieved']}
    View={InitiativeCitation} Detail={InitiativeDetail} />
)
