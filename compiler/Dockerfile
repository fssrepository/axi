FROM golang:1.26-bookworm AS build
WORKDIR /src
COPY . .
RUN CGO_ENABLED=0 go build -buildvcs=false -trimpath -o /axic ./cmd/axic

FROM scratch
COPY --from=build /axic /axic
ENTRYPOINT ["/axic"]
