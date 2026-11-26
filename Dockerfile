# Build the React interface. Only the gateway image needs these files.
FROM node:22-alpine AS frontend
WORKDIR /frontend
COPY package.json package-lock.json ./
RUN npm ci
COPY index.html vite.config.js ./
COPY src ./src
COPY public ./public
RUN npm run build

# Compile every service from the same module.
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
RUN CGO_ENABLED=0 go build -trimpath -o /out/auth ./cmd/auth \
	&& CGO_ENABLED=0 go build -trimpath -o /out/messages ./cmd/messages \
	&& CGO_ENABLED=0 go build -trimpath -o /out/gateway ./cmd/gateway \
	&& CGO_ENABLED=0 go build -trimpath -o /out/split-legacy ./cmd/split-legacy

FROM alpine:3.21 AS runtime
RUN apk add --no-cache ca-certificates wget \
	&& adduser -D -h /app appuser
WORKDIR /app
USER appuser

FROM runtime AS auth
COPY --from=build /out/auth ./auth
ENV PORT=8080
EXPOSE 8080
CMD ["./auth"]

FROM runtime AS messages
USER root
RUN mkdir -p /app/media && chown appuser:appuser /app/media
USER appuser
COPY --from=build /out/messages ./messages
ENV PORT=8080
ENV MEDIA_DIR=/app/media
EXPOSE 8080
CMD ["./messages"]

FROM runtime AS gateway
COPY --from=build /out/gateway ./gateway
COPY --from=frontend /frontend/dist ./public
ENV PORT=8080
ENV STATIC_DIR=/app/public
EXPOSE 8080
CMD ["./gateway"]

FROM runtime AS split-legacy
COPY --from=build /out/split-legacy ./split-legacy
CMD ["./split-legacy"]
