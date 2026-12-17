import React from 'react'
import { DeliveryExamples } from '../delivery-examples'
import { RoleCard } from './card'
import { RoleDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Role/Card',
  component: RoleCard,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="role" view="card" View={RoleCard} Detail={RoleDetail} />
)
