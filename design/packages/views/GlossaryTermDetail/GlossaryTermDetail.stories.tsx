import React from 'react'
import { CapabilityExamplesExamples as Examples } from '@afakt/fixtures'
import { GlossaryTermDetail } from './GlossaryTermDetail'

export default {
  title: 'Platforms/Web/Views/Glossary term/Detail',
  component: GlossaryTermDetail,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="glossary-term" view="detail" states={['Proposed', 'Deprecated']}
    View={GlossaryTermDetail} Detail={GlossaryTermDetail} />
)
