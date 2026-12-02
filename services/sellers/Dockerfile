FROM golang:1.27.4-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY contracts ./contracts
COPY platform ./platform
COPY services/sellers ./services/sellers
RUN go build -o /sellers ./services/sellers/cmd/sellers
FROM alpine:3.23
COPY --from=build /sellers /sellers
USER 65532:65532
EXPOSE 8093
ENTRYPOINT ["/sellers"]
