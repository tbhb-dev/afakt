// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The block highlights its language and offers a copy button.
import { CodeBlock } from './CodeBlock'

export default function RetryConfig() {
  return <CodeBlock language="yaml" code={'feed:\n  timeout: 5s\n  retries: 1\n'} />
}
