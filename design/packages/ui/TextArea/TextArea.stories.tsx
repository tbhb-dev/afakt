import React from 'react'
import { TextArea } from './TextArea'

export default { tags: ['experimental'], title: 'Components/Text area', component: TextArea }

export const Default = () => <TextArea label="Reason for retry" rows={3} required />
