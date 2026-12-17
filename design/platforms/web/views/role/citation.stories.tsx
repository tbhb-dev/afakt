import React from 'react'
import { DeliveryExamples } from '../delivery-examples'
import { RoleCitation } from './citation'
import { RoleDetail } from './detail'

export default {
  title: 'Platforms/Web/Views/Role/Citation',
  component: RoleCitation,
  parameters: { layout: 'fullscreen' },
}

export const States = () => (
  <DeliveryExamples object="role" view="citation" View={RoleCitation} Detail={RoleDetail} />
)
