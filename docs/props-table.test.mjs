// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

import assert from "node:assert/strict"
import test from "node:test"
import { propsTable } from "./src/props-table.mjs"

const table = (props, { head = "", params = "props" } = {}) =>
  propsTable(`import { Box as R } from 'radix-ui'\n${head}\nexport function Demo(${params}: ${props}) { return <R.Root /> }`, "Demo")
const type = (written, head) => table(`{\n  /** A value. */\n  value: ${written}\n}`, { head }).rows[0].type

test("a table that leaves something out stops the build", () => {
  assert.throws(() => table("{}"), /Demo lists no props/)
  assert.throws(() => table("React.ComponentProps<typeof R.Root>"), /Demo lists no props/)
  assert.throws(() => type("unknown"), /type of Demo.value is unknown/)
  assert.throws(() => type("keyof typeof missing"), /type of Demo.value is unknown/)
  assert.throws(() => table("React.ComponentProps<'a'>", { params: "{ rel = 'next', ...props }" }), /type of Demo.rel is unknown/)
  assert.throws(() => table("{ value: string }"), /Demo.value has no TSDoc description/)
  assert.throws(() => table("{ /** A value. */ value: string } & Other"), /Demo inherits the props of Other/)
  assert.throws(() => table("{ /** A value. */ value: string } & React.ComponentProps<typeof X.Root>", { head: "import { Box as X } from './box'" }),
    /Demo inherits the props of React.ComponentProps<typeof X.Root>/)
  assert.throws(() => propsTable("", "Demo"), /./)
})

test("a row has the prop's type, default and description", () => {
  const { note, rows } = table("{\n  /** The size,\n   * in `px`. */\n  size?: number\n}", { params: "{ size = 4 }" })
  assert.equal(note, undefined)
  assert.deepEqual(rows, [{ name: "size", type: "number", required: "No", fallback: "4", description: "The size, in `px`." }])
})

test("a type shows its values in place of its name", () => {
  assert.equal(type("keyof typeof marks", "const marks = { On: 1, 'Not on': 2 }"), "'On' | 'Not on'")
  assert.equal(type("readonly Item[]", "type Item = {\n  id: string\n  size?: number\n}"), "readonly { id: string; size?: number }[]")
  assert.equal(type("Item[]", "type Item = {\n  /** The key,\n   * in full. */\n  id: string\n  size?: number\n}"), "{ id: string; size?: number }[]")
  assert.equal(type("(Size | null)[][]", "type Size = 1 | 2"), "(Size | null)[][]")
  assert.equal(type("(() => void)[]"), "(() => void)[]")
  assert.equal(type("Size", "type Size =\n  | 1\n  | 2"), "1 | 2")
})

test("a note names what the component wraps", () => {
  const note = props => table(`${props} & {\n  /** A value. */\n  value: string\n}`).note
  assert.equal(note("React.ComponentProps<typeof R.Root>"), "Also accepts the props of the Radix `Box` root.")
  assert.equal(note("Omit<React.ComponentProps<'input'>, 'className' | 'type'>"),
    "Also accepts the props of the HTML `input` element, except `className` and `type`, which it sets itself.")
  assert.equal(note("OmitEach<React.ComponentProps<typeof R.Root>, 'children'>"),
    "Also accepts the props of the Radix `Box` root, except `children`, which it sets itself.")
})
