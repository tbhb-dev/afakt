// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Definitions that several page types share.
package docs

import "time"

#OneLine: string & =~"\\S" & !~"[\\r\\n]"
#Slug:    =~"^[a-z0-9]+(-[a-z0-9]+)*$"
#Date:    string & time.Format("2006-01-02")

// A UUIDv7 in TypeID's base 32, without a prefix. Two characters hold the UUID's version and variant.
#Id: =~"^[0-7][0-9a-hjkmnp-tv-z]{9}[ef][0-9a-hjkmnp-tv-z]{2}[89abrstv][0-9a-hjkmnp-tv-z]{12}$"
