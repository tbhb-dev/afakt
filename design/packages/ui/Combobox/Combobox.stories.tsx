import React from 'react'
import { Combobox } from './Combobox'

export default { title: 'Components/Combobox', component: Combobox }

export const Default = () => <Combobox label="Repository" options={['afakt', 'afakt-docs']} required />
