import { describe, expect, it } from "vitest";
import { handler } from "./index.js";

describe("handler", () => {
  it("answers 200 with the greeting", async () => {
    const res = await handler();
    expect(res).toMatchObject({ statusCode: 200, body: "Hello from {{PROJECT}}" });
  });
});
