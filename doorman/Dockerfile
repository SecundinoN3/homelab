FROM docker.io/library/golang:1.27.4-alpine AS build
WORKDIR /src
COPY go.mod *.go ./
RUN CGO_ENABLED=0 go test ./...
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /doorman .

FROM scratch
COPY --from=build /doorman /doorman
USER 65534:65534
ENTRYPOINT ["/doorman"]
