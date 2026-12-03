FROM golang:1 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o bootstrap .

FROM public.ecr.aws/lambda/provided:al2023
# The base image's entrypoint runs /var/runtime/bootstrap, in Lambda and under
# the local runtime emulator alike.
COPY --from=build /src/bootstrap ${LAMBDA_RUNTIME_DIR}/bootstrap
CMD ["bootstrap"]
