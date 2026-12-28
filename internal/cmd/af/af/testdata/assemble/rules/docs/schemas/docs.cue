// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package docs

#Common: {type!: string, ...}
#Record: #Common
generic: frontmatter: #Common
pages: Index: generic
records: rules: #Record & {"x-afakt-rules-status"?: string}
relations: {}
