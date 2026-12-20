// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// A unified diff of one Go file, highlighted by its extension.
import { DiffViewer } from './DiffViewer'

const patch = `diff --git a/feed/client.go b/feed/client.go
--- a/feed/client.go
+++ b/feed/client.go
@@ -12,6 +12,6 @@ func NewClient(base string) *Client {
 	return &Client{
 		base: base,
-		timeout: 2 * time.Second,
+		timeout: 5 * time.Second,
 		retries: 1,
 	}
 }
`

export default function TimeoutChange() {
  return <DiffViewer patch={patch} />
}
