import React from 'react'
import { DeliveryExamplesDeliveryExamples as DeliveryExamples } from '@afakt/fixtures'
import { RoleCitation } from './RoleCitation'
import { RoleDetail } from '../RoleDetail/RoleDetail'

export default {
  title: 'Platforms/Web/Views/Role/Citation',
  component: RoleCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="role" view="citation" View={RoleCitation} Detail={RoleDetail} />
)
