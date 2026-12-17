import React from 'react'
import { Pair } from './pair'
import { TermHelp } from '../../components/term-help'

export const GlossaryHelp = () => (
  <Pair rule="Use the same term in the label and its definition"
    good={<div>Build 2 <TermHelp term="Build" definition="A build workflow runs under the issue workflow." /></div>}
    bad={<div>Job 2 <TermHelp term="Job" definition="A build workflow runs under the issue workflow." /></div>} />
)

export default {
  title: 'Content/Vocabulary',
  parameters: { layout: 'fullscreen' },
}
