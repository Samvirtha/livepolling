# Stage 1: build the SPA. VITE_API_URL is baked at build time (empty = same
# origin, nginx proxies /api to the backend container).
FROM node:22-alpine AS build
WORKDIR /src
COPY package.json package-lock.json ./
RUN npm ci
COPY . .
ARG VITE_API_URL=""
ENV VITE_API_URL=$VITE_API_URL
RUN npm run build

# Stage 2: serve with nginx; proxy /api to the backend so the whole app is
# one origin (no CORS in this mode) and SSE streams pass through unbuffered.
FROM nginx:1.27-alpine
COPY nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=build /src/dist /usr/share/nginx/html
EXPOSE 80
