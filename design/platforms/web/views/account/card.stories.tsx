import React from 'react'
import { AccountCard } from './card'
import { Examples } from '../object-examples'

export default {
  title: 'Platforms/Web/Views/Account/Card',
  component: AccountCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <Examples object="account" layout="card" View={AccountCard} />
)
