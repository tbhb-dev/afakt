// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The workspace holds neither file: Bazel generates both (../BUILD.bazel).
import "./generated.css";
import values from "./generated.json?url";

export default { title: "Generated" };

export const Linked = {
  render: () => (
    <p className="generated">
      <a href={values}>Values</a>
    </p>
  ),
};
