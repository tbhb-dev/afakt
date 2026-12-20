// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// A determinate bar beside the words that say what is loading and how far it got.
import { Progress } from './Progress'

export default function UploadProgress() {
  return (
    <div className="designed">
      <p id="upload">Uploading build logs · 3 of 5 files</p>
      <Progress value={60} aria-labelledby="upload" />
    </div>
  )
}
