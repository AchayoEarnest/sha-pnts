FROM node:22-alpine AS build
WORKDIR /web
COPY . .
RUN npm install && npm run build
FROM nginx:1.27-alpine
COPY nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=build /web/dist /usr/share/nginx/html
