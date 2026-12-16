# The image tag must match the "playwright" version in package.json, so the
# browsers in the image are the ones that library expects.
FROM mcr.microsoft.com/playwright:v1.66.0-noble AS build

WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci
COPY tsconfig.json ./
COPY src ./src
COPY test ./test
RUN npm test && npm prune --omit=dev

FROM mcr.microsoft.com/playwright:v1.66.0-noble

WORKDIR /app
ENV NODE_ENV=production PORT=3000
COPY --from=build /app/package.json ./
COPY --from=build /app/node_modules ./node_modules
COPY --from=build /app/dist/src ./dist/src

USER pwuser
EXPOSE 3000
CMD ["node", "dist/src/server.js"]
