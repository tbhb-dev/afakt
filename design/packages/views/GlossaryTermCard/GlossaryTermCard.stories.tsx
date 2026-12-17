import React from 'react'
import { CapabilityExamplesExamples as Examples } from '@afakt/fixtures'
import { GlossaryTermCard } from './GlossaryTermCard'
import { GlossaryTermDetail } from '../GlossaryTermDetail/GlossaryTermDetail'

export default {
  title: 'Platforms/Web/Views/Glossary term/Card',
  component: GlossaryTermCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="glossary-term" view="card" states={['Proposed', 'Deprecated']}
    View={GlossaryTermCard} Detail={GlossaryTermDetail} />
)
