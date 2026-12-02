# Build context: this directory. go.mod must require a templatic release
# and drop the replace of this checkout: ../.. is outside the context.

# npm ci, then Tailwind's CSS: it scans the sources for class names.
FROM node:26-slim AS npm
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY . .
RUN npm run css

# generate, then build: the bundle and the binary.
FROM golang:1.27 AS build
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=npm /app/node_modules ./node_modules
COPY --from=npm /app/client/tailwind.out.css ./client/tailwind.out.css
RUN go tool templatic generate
RUN CGO_ENABLED=0 go build -trimpath -o /app-server ./cmd/stdlib

# Run: the binary reads the bundle and public/ from its working directory.
# Set TC_KEY (32+ random bytes), shared by every replica.
FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=build /app-server /usr/local/bin/app
COPY --from=build /app/.templatic/dist ./.templatic/dist
COPY --from=build /app/public ./public
ENV ADDR=:8080
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/app"]
