import type { APIGatewayProxyResultV2 } from "aws-lambda";

// The API Gateway proxy response shape: an HTTP API returns it to the caller,
// and a scheduled invoke ignores it.
export const handler = async (): Promise<APIGatewayProxyResultV2> => ({
  statusCode: 200,
  headers: { "content-type": "text/plain" },
  body: "Hello from {{PROJECT}}",
});
