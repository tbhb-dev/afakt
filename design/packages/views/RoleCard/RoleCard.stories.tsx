import React from 'react'
import { DeliveryExamplesDeliveryExamples as DeliveryExamples } from '@afakt/fixtures'
import { RoleCard } from './RoleCard'
import { RoleDetail } from '../RoleDetail/RoleDetail'

export default {
  title: 'Platforms/Web/Views/Role/Card',
  component: RoleCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="role" view="card" View={RoleCard} Detail={RoleDetail} />
)
