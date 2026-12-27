# Image of the static site. No setting is frozen in it but PUBLIC_API: see DEPLOIEMENT.md.
#   podman build -t gw2-site .
FROM docker.io/library/node:24.24.0-trixie AS build
WORKDIR /site
COPY package.json package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY scripts/recuperer-guides.sh scripts/
# Commit of gw2_guides to publish. Empty: the latest one, or the one of the build
# cache; build with --no-cache to be sure to get the latest.
ARG GUIDES_COMMIT=
RUN sh scripts/recuperer-guides.sh \
 && if [ -n "$GUIDES_COMMIT" ]; then \
      git -C source fetch -q --depth 1 origin "$GUIDES_COMMIT" && git -C source checkout -q FETCH_HEAD; \
    fi \
 && echo "guides: $(git -C source rev-parse HEAD)"
COPY . .
# "/": history server under /api/, at the same address as the site. Empty: history closed.
ARG PUBLIC_API=/
RUN PUBLIC_API="$PUBLIC_API" ASTRO_TELEMETRY_DISABLED=1 npm run build

FROM docker.io/nginxinc/nginx-unprivileged:1.31.7-alpine3.24-slim
COPY deploy/nginx.conf /etc/nginx/nginx.conf
COPY deploy/site.conf.template /etc/nginx/templates/site.conf.template
COPY --from=build /site/dist /srv/site
# Sites allowed to show the portal in an iframe, separated by spaces. Same default as
# HOTES_IFRAME in src/config.js, checked by tests/deploy.test.mjs.
ENV IFRAME_HOSTS="https://vote-guilde.uberjoe01.workers.dev"
# Only /tmp is written to: the root file system can be read-only.
ENV NGINX_ENVSUBST_OUTPUT_DIR=/tmp NGINX_ENVSUBST_FILTER=^IFRAME_HOSTS$ NGINX_ENTRYPOINT_QUIET_LOGS=1
EXPOSE 8080
