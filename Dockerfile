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

# distroless/static has no libc, so build a static ffmpeg with only what WAV to FLAC conversion needs.
FROM alpine:3.22 AS ffmpeg
RUN apk add --no-cache build-base git
WORKDIR /src
# n9.0.3
ARG FFMPEG_COMMIT=76c070aa057b590b75343e848f8b98b03c496572
RUN git init -q . \
    && git fetch -q --depth 1 https://github.com/FFmpeg/FFmpeg.git ${FFMPEG_COMMIT} \
    && git checkout -q FETCH_HEAD
RUN ./configure --disable-everything --disable-autodetect --disable-network --disable-doc --disable-debug \
        --disable-ffplay --disable-ffprobe --disable-x86asm --extra-ldflags=-static \
        --enable-protocol=file,pipe,fd --enable-demuxer=wav,flac --enable-muxer=flac,md5 --enable-parser=flac \
        --enable-decoder=pcm_u8,pcm_s16le,pcm_s24le,pcm_s32le,pcm_f32le,flac --enable-encoder=flac,pcm_s24le,pcm_s32le \
        --enable-filter=aresample,aformat,anull \
    && make -j"$(nproc)" ffmpeg \
    && strip ffmpeg

FROM gcr.io/distroless/static-debian12
COPY --from=server /dllocal /dllocal
COPY --from=ffmpeg /src/ffmpeg /usr/local/bin/ffmpeg
COPY --from=web /web/dist /srv/static
ENV DATA_DIR=/data STATIC_DIR=/srv/static
VOLUME /data
EXPOSE 8000
HEALTHCHECK --interval=30s --timeout=5s CMD ["/dllocal", "healthcheck"]
ENTRYPOINT ["/dllocal"]
