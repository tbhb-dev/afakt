// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import sharp from "astro/assets/services/sharp"

export default {
  ...sharp,
  validateOptions(options, config) {
    if (options.src.format === "png" && /[a-f0-9]{64}-(light|dark)/.test(options.src.src)) options.format = "png"
    return sharp.validateOptions(options, config)
  },
}
