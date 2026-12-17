import React from 'react'
import { Examples } from '../capability-examples'
import { GlossaryTermCitation } from './citation'
import { GlossaryTermDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Glossary term/Citation',
  component: GlossaryTermCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="glossary-term" view="citation" states={['Proposed', 'Deprecated']}
    View={GlossaryTermCitation} Detail={GlossaryTermDetail} />
)
