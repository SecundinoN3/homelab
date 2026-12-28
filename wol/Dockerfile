FROM golang:1.27.4-alpine AS build
WORKDIR /src
COPY go.mod *.go ./
RUN CGO_ENABLED=0 go test ./...
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /wol .

FROM scratch
COPY --from=build /wol /wol
USER 65534:65534
ENTRYPOINT ["/wol"]
