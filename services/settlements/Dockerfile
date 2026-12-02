FROM golang:1.27.4-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY contracts ./contracts
COPY platform ./platform
COPY services/settlements ./services/settlements
RUN go build -o /settlements ./services/settlements/cmd/settlements
FROM alpine:3.23
COPY --from=build /settlements /settlements
USER 65532:65532
EXPOSE 8098
ENTRYPOINT ["/settlements"]
