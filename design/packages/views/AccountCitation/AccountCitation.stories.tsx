import React from 'react'
import { AccountCitation } from './AccountCitation'
import { ObjectExamplesExamples as Examples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Account/Citation',
  component: AccountCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="account" layout="citation" View={AccountCitation} />
)
