// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Folders hold the changed files, each with its status and line counts.
import React from 'react'
import { FileTree } from './FileTree'

export default function ChangedFiles() {
  const [selected, setSelected] = React.useState('feed/client.go')
  return (
    <FileTree
      label="Changed files"
      selectedPath={selected}
      onSelect={setSelected}
      files={[
        { path: 'feed/client.go', change: { status: 'Modified', added: 1, deleted: 1 } },
        { path: 'feed/client_test.go', change: { status: 'Added', added: 24, deleted: 0 } },
        { path: 'docs/feed.md', change: { status: 'Modified', added: 3, deleted: 1 } },
      ]}
    />
  )
}
