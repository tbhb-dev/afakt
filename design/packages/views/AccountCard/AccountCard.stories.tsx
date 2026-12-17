import React from 'react'
import { AccountCard } from './AccountCard'
import { ObjectExamplesExamples as Examples } from '@afakt/fixtures'

export default {
  title: 'Platforms/Web/Views/Account/Card',
  component: AccountCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="account" layout="card" View={AccountCard} />
)
