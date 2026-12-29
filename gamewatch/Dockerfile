FROM docker.io/library/golang:1.27.4-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /gamewatch .

FROM docker.io/library/ubuntu:24.04
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates stockfish tzdata && rm -rf /var/lib/apt/lists/*
COPY --from=build /gamewatch /gamewatch
USER 65534:65534
ENTRYPOINT ["/gamewatch"]
