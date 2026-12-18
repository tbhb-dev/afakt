// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

export default {
  name: "starlight-breadcrumbs",
  hooks: {
    "config:setup"({ addRouteMiddleware }) {
      addRouteMiddleware({ entrypoint: "@afakt/starlight-breadcrumbs/middleware", order: "post" })
    },
  },
}
