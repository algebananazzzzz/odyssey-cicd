FROM node:22 AS build
WORKDIR /app
COPY package*.json ./
RUN npm ci
COPY . .
RUN npm run build

FROM public.ecr.aws/lambda/nodejs:22
COPY --from=build /app/dist/index.js ${LAMBDA_TASK_ROOT}/
CMD ["index.handler"]
