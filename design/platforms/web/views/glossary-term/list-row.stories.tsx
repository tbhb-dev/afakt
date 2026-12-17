import React from 'react'
import { Examples } from '../capability-examples'
import { GlossaryTermListRow } from './list-row'
import { GlossaryTermDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Glossary term/List row',
  component: GlossaryTermListRow,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="glossary-term" view="list-row" states={['Proposed', 'Deprecated']}
    View={GlossaryTermListRow} Detail={GlossaryTermDetail} />
)
