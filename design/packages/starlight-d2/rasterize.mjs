// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import sharp from "sharp"

const [, , svg, png] = process.argv
await sharp(svg).png().toFile(png)
