FROM node:22-alpine AS web
WORKDIR /web
COPY web/package*.json ./
RUN npm ci
COPY web .
RUN npm run build

FROM golang:1.26-alpine AS server
WORKDIR /src
COPY server/go.mod server/go.sum ./
RUN go mod download
COPY server .
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /dllocal .

FROM gcr.io/distroless/static-debian12
COPY --from=server /dllocal /dllocal
COPY --from=web /web/dist /srv/static
ENV DATA_DIR=/data STATIC_DIR=/srv/static
VOLUME /data
EXPOSE 8000
HEALTHCHECK --interval=30s --timeout=5s CMD ["/dllocal", "healthcheck"]
ENTRYPOINT ["/dllocal"]
