// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Hold Command or Control to pick more than one label.
import { Multiselect } from './Multiselect'

export default function LabelPicker() {
  return <Multiselect label="Labels" options={['design', 'docs', 'infra', 'security']} defaultValue={['design', 'docs']} />
}
