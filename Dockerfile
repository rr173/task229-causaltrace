FROM docker.m.daocloud.io/library/golang:1.26.3-bookworm AS builder

ENV CGO_ENABLED=0
ENV GOTOOLCHAIN=local
ENV GOPROXY=https://goproxy.cn,direct
ENV GOSUMDB=sum.golang.google.cn

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN go build -o /out/causaltrace ./cmd/causaltrace

FROM docker.m.daocloud.io/library/alpine:3.20

WORKDIR /app
COPY --from=builder /out/causaltrace /app/causaltrace

ENTRYPOINT ["/app/causaltrace"]
CMD ["--smoke-test"]
