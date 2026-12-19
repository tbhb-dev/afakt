import React from 'react'
import { TextField } from './TextField'

export default { tags: ['draft'], title: 'Components/Text field', component: TextField }

export const Default = () => <TextField label="Branch" defaultValue="main" required />
