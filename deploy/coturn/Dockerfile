# syntax=docker/dockerfile:1

# coturn/coturn:4.19.2-r0-alpine pinned by tag and multi-arch index digest.
# The base image runs as nobody:nogroup (65534:65534) and ships /usr/bin/turnserver.
FROM coturn/coturn:4.19.2-r0-alpine@sha256:974824bdefa8759b7aa4508daf5066fdd9f5411e925055b6132fb2904aecca01 AS runtime

# The upstream image sets the file capability cap_net_bind_service+ep on
# /usr/bin/turnserver. With the production `cap_drop: ALL` policy that
# capability is not in the bounding set, so execve fails with EPERM. PeerDrop
# binds only unprivileged ports (3478 and 49152-65535), so re-creating the
# binary without the file xattr removes the requirement. BuildKit COPY keeps
# xattrs, so copy through a fresh inode inside the build instead. The base
# image defaults to nobody, so switch to root for this image-build step only.
# `apk upgrade` applies patched Alpine packages (busybox, OpenSSL, sqlite, ...)
# available for the pinned Alpine branch; rebuild regularly to pick them up.
USER root
RUN apk upgrade --no-cache \
    && cp /usr/bin/turnserver /usr/bin/turnserver.clean \
    && chmod 0755 /usr/bin/turnserver.clean \
    && mv /usr/bin/turnserver.clean /usr/bin/turnserver

COPY --chmod=0755 deploy/coturn/entrypoint.sh /usr/local/bin/peerdrop-coturn-entrypoint

USER 65534:65534
ENTRYPOINT ["/usr/local/bin/peerdrop-coturn-entrypoint"]
CMD []
