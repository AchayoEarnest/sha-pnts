FROM golang:1.23-alpine AS build
WORKDIR /src
COPY go.mod *.go ./
RUN go mod tidy && CGO_ENABLED=0 go build -o /app .
FROM alpine:3.20
COPY --from=build /app /app
USER nobody
ENTRYPOINT ["/app"]
