// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// radix_palettes keeps Radix's exact sRGB colors: for every scale, step and
// mode, the bytes that `components` and `alpha` stand for are the ones in
// the hex value that @radix-ui/colors exports.

import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import * as radixColors from "@radix-ui/colors";

const runfiles = process.env.RUNFILES_DIR ?? process.env.TEST_SRCDIR;
const files = process.env.AFAKT_PALETTES.split(" ");
const radix = { ...radixColors };
const steps = Array.from({ length: 12 }, (_, i) => i + 1);
const byte = (value) => {
  const n = Math.round(value * 255);
  assert.equal(value, n / 255, `${value} is rounded`);
  return n.toString(16).padStart(2, "0");
};

let colors = 0;
for (const scale of process.env.AFAKT_RADIX_SCALES.split(" ")) {
  for (const mode of ["light", "dark"]) {
    const name = `${scale}.${mode}.tokens.json`;
    const path = files.find((f) => f.endsWith(`/${name}`));
    assert.ok(path, `${name} isn't generated`);
    const { $type, $description, ...group } = JSON.parse(
      readFileSync(join(runfiles, path), "utf8"),
    ).palette[scale];
    assert.equal($type, "color", name);
    const key = mode === "dark" ? `${scale}Dark` : scale;
    const expected = Object.fromEntries([
      ...steps.map((s) => [s, radix[key][`${scale}${s}`]]),
      // An opaque alpha step has no alpha byte in Radix's hex.
      ...steps.map((s) => [
        `a${s}`,
        radix[`${key}A`][`${scale}A${s}`].padEnd(9, "f"),
      ]),
    ]);
    const actual = Object.fromEntries(
      Object.entries(group).map(([step, { $value }]) => {
        const { colorSpace, components, alpha, hex } = $value;
        assert.equal(colorSpace, "srgb", `${name}: ${step}`);
        const opaque = `#${components.map(byte).join("")}`;
        assert.equal(hex, opaque, `${name}: ${step}`);
        colors += 1;
        return [step, opaque + (alpha === undefined ? "" : byte(alpha))];
      }),
    );
    assert.deepEqual(actual, expected, name);
  }
}
console.log(`palettes_test: ${colors} colors match @radix-ui/colors`);
