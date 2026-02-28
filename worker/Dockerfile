FROM golang:1.23.2 AS build

WORKDIR /build
COPY . .

RUN go mod download
RUN CGO_ENABLED=0 go build -o service cmd/service.go

FROM gcr.io/distroless/static-debian12

WORKDIR /app
COPY --from=build /build/service service

EXPOSE 8080
CMD ["/app/service"]
