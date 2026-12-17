import React from 'react'
import { CapabilityExamplesExamples as Examples } from '@afakt/fixtures'
import { GlossaryTermListRow } from './GlossaryTermListRow'
import { GlossaryTermDetail } from '../GlossaryTermDetail/GlossaryTermDetail'

export default {
  title: 'Platforms/Web/Views/Glossary term/List row',
  component: GlossaryTermListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="glossary-term" view="list-row" states={['Proposed', 'Deprecated']}
    View={GlossaryTermListRow} Detail={GlossaryTermDetail} />
)
