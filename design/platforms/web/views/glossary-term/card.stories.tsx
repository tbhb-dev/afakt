import React from 'react'
import { Examples } from '../capability-examples'
import { GlossaryTermCard } from './card'
import { GlossaryTermDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Glossary term/Card',
  component: GlossaryTermCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="glossary-term" view="card" states={['Proposed', 'Deprecated']}
    View={GlossaryTermCard} Detail={GlossaryTermDetail} />
)
