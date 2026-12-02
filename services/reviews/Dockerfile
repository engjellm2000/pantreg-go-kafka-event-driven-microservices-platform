FROM golang:1.27.4-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY contracts ./contracts
COPY platform ./platform
COPY services/reviews ./services/reviews
RUN go build -o /reviews ./services/reviews/cmd/reviews
FROM alpine:3.23
COPY --from=build /reviews /reviews
USER 65532:65532
EXPOSE 8096
ENTRYPOINT ["/reviews"]
