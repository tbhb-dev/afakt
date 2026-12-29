// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// A profile whose secret no longer works, with the command that replaces it.
import React from 'react'
import { ActionNeeded } from './ActionNeeded'

export default function NewSecret() {
  return (
    <ActionNeeded title="Codex · primary" state="Needs a new secret" command="afakt secret rotate codex-login">
      The secret no longer works. Sign in again on the server’s computer:
    </ActionNeeded>
  )
}
