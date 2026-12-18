# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns
FROM gcr.io/distroless/static-debian12:nonroot
ARG TARGETARCH
COPY --chmod=755 afakt-linux_${TARGETARCH} /afakt
ENTRYPOINT ["/afakt", "server"]
