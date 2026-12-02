FROM golang:1.27.4-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY contracts ./contracts
COPY platform ./platform
COPY services/cart ./services/cart
RUN go build -o /cart ./services/cart/cmd/cart
FROM alpine:3.23
COPY --from=build /cart /cart
USER 65532:65532
EXPOSE 8088
ENTRYPOINT ["/cart"]
