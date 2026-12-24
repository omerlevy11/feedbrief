# Builds the feedbrief server and the app's web build. See "Deploy on
# Render" in the README.
FROM node:22 AS web
WORKDIR /app
COPY app/package.json app/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY app/ ./
RUN EXPO_NO_TELEMETRY=1 npx expo export --platform web

FROM golang:1.25 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/feedbrief ./cmd/feedbrief

# distroless/static has CA certificates (needed for HTTPS feeds and the
# Claude API) and runs as a non-root user.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/feedbrief /usr/local/bin/feedbrief
COPY --from=web /app/dist /srv/web
COPY examples/config.json /etc/feedbrief/config.json
EXPOSE 10000
ENTRYPOINT ["/usr/local/bin/feedbrief", "serve", "--config", "/etc/feedbrief/config.json", "--addr", ":10000", "--web-dir", "/srv/web"]
