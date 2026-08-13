FROM node:22-alpine

ENV NODE_ENV=production
WORKDIR /app

COPY package*.json ./
RUN npm ci --omit=dev
COPY src ./src
COPY --chown=node:node config/models.json /home/node/.pi/agent/models.json

USER node
EXPOSE 8765
CMD ["npm", "start"]
