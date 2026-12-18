import React from 'react'
import { Permissives } from './Permissives'

export default { title: 'Patterns/Permissives', component: Permissives }

export const Default = () => (
  <Permissives conditions={[
    { name: 'Checks', met: true },
    { name: 'Review', met: false },
    { name: 'Budget', met: false, bypass: { actor: 'Morgan', reason: 'Restore service' } },
  ]} />
)
