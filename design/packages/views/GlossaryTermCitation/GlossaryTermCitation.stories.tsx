import React from 'react'
import { CapabilityExamplesExamples as Examples } from '@afakt/fixtures'
import { GlossaryTermCitation } from './GlossaryTermCitation'
import { GlossaryTermDetail } from '../GlossaryTermDetail/GlossaryTermDetail'

export default {
  title: 'Platforms/Web/Views/Glossary term/Citation',
  component: GlossaryTermCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="glossary-term" view="citation" states={['Proposed', 'Deprecated']}
    View={GlossaryTermCitation} Detail={GlossaryTermDetail} />
)
