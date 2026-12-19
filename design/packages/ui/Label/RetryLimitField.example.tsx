// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// A field after a failed check. The guided version keeps its label,
// optional marker, units and correction visible, and ties the help and
// error to the input. The bare version leaves only a placeholder and a
// generic error.
import React from 'react'
import { Label } from './Label'

export default function RetryLimitField({ guided }: { guided: boolean }) {
  const id = React.useId()
  return (
    <>
      {guided && <Label htmlFor={id}>Retry limit <span className="muted">Optional</span></Label>}
      {guided && <span id={id + '-help'}>Enter whole attempts, from 0 to 5.</span>}
      <input id={id} className="rx-input" placeholder="Retry limit" defaultValue="7" aria-invalid
        aria-describedby={guided ? id + '-help ' + id + '-error' : undefined} />
      <span className="rx-error" id={id + '-error'}>
        {guided ? 'Enter a retry limit from 0 to 5 attempts.' : 'Invalid'}
      </span>
    </>
  )
}
