FROM node:22-bookworm-slim AS web
WORKDIR /web
COPY web/ .
RUN npm install && npm run typecheck && npm run build

FROM golang:1.24-bookworm AS build
RUN apt-get update && apt-get install -y --no-install-recommends libpq5
WORKDIR /src
COPY . .
RUN CGO_ENABLED=1 go build -trimpath -o /studyhub ./cmd/studyhub

FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends libpq5 ca-certificates \
    && rm -rf /var/lib/apt/lists/*
COPY --from=build /studyhub /usr/local/bin/studyhub
COPY --from=web /web/dist /srv/web
ENV STUDYHUB_ADDR=:8080 STUDYHUB_WEB_DIR=/srv/web
USER 65534
EXPOSE 8080
ENTRYPOINT ["studyhub"]
