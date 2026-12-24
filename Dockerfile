# Builds the feedbrief server. See "Deploy on Render" in the README.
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
COPY examples/config.json /etc/feedbrief/config.json
EXPOSE 10000
ENTRYPOINT ["/usr/local/bin/feedbrief", "serve", "--config", "/etc/feedbrief/config.json", "--addr", ":10000"]
