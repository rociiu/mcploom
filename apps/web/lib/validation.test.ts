import { describe, expect, it } from "vitest";
import { isAbsoluteHttpUrl, parseJsonObject } from "./validation";

describe("validation helpers", () => {
  it("accepts only absolute HTTP URLs", () => {
    expect(isAbsoluteHttpUrl("https://api.acme.test/v1")).toBe(true);
    expect(isAbsoluteHttpUrl("http://localhost:8080/graphql")).toBe(true);
    expect(isAbsoluteHttpUrl("/api/v1")).toBe(false);
    expect(isAbsoluteHttpUrl("ftp://api.acme.test")).toBe(false);
    expect(isAbsoluteHttpUrl("not a url")).toBe(false);
  });

  it("parses JSON objects only", () => {
    expect(parseJsonObject('{"token":"x"}', "Config")).toEqual({ token: "x" });
    expect(parseJsonObject("", "Config")).toEqual({});
    expect(() => parseJsonObject("[1]", "Config")).toThrow("Config must be a JSON object");
    expect(() => parseJsonObject("{", "Config")).toThrow("Config is not valid JSON");
  });
});
