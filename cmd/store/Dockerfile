FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/store ./cmd/store
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -o /service ./cmd/store

FROM scratch
COPY --from=build /service /service
EXPOSE 8080
ENTRYPOINT ["/service"]
