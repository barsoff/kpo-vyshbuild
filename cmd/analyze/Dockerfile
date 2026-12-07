FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
COPY cmd/analyze ./cmd/analyze
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -o /service ./cmd/analyze

FROM scratch
COPY --from=build /service /service
EXPOSE 8080
ENTRYPOINT ["/service"]
