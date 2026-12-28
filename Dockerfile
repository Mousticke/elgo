FROM golang:1 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /elgo ./cmd/elgo

FROM gcr.io/distroless/static-debian12
COPY --from=build /elgo /elgo
ENTRYPOINT ["/elgo"]