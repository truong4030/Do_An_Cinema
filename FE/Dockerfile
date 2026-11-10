FROM node:18-alpine AS builder

WORKDIR /app

COPY package*.json ./

RUN npm ci

COPY . .

ARG REACT_APP_API_URL=/api/v1
ARG REACT_APP_MOVIE_API_URL=/api/v1
ARG REACT_APP_USER_API_URL=/api/v1
ARG REACT_APP_WS_URL=ws://localhost/ws/v1/notifications
ENV REACT_APP_API_URL=$REACT_APP_API_URL
ENV REACT_APP_MOVIE_API_URL=$REACT_APP_MOVIE_API_URL
ENV REACT_APP_USER_API_URL=$REACT_APP_USER_API_URL
ENV REACT_APP_WS_URL=$REACT_APP_WS_URL
RUN npm run build

FROM nginx:1.27-alpine

COPY --from=builder /app/build /usr/share/nginx/html
COPY nginx.conf /etc/nginx/conf.d/default.conf

EXPOSE 80
