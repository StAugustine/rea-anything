import http from "node:http";
import type { AddressInfo } from "node:net";
import { describe, expect, it } from "vitest";
import { withPeer } from "../../forwarded.mjs";

describe("withPeer", () => {
  it("uses the peer when nothing was forwarded", () => {
    expect(withPeer(undefined, "198.51.100.4")).toBe("198.51.100.4");
  });

  it("appends the peer after client-supplied hops", () => {
    expect(withPeer("203.0.113.1", "198.51.100.4")).toBe("203.0.113.1, 198.51.100.4");
    expect(withPeer(["203.0.113.1", "203.0.113.2"], "198.51.100.4")).toBe("203.0.113.1, 203.0.113.2, 198.51.100.4");
  });

  it("leaves the header alone without a peer", () => {
    expect(withPeer("203.0.113.1", undefined)).toBe("203.0.113.1");
  });
});

describe("request hook", () => {
  it("makes the real peer the last hop a handler sees", async () => {
    const server = http.createServer((request, response) => {
      response.end(String(request.headers["x-forwarded-for"]));
    });
    await new Promise<void>((resolve) => server.listen(0, "127.0.0.1", resolve));
    const { port } = server.address() as AddressInfo;
    const response = await fetch(`http://127.0.0.1:${port}/`, { headers: { "X-Forwarded-For": "203.0.113.9" } });
    const seen = await response.text();
    await new Promise((resolve) => server.close(resolve));
    expect(seen).toBe("203.0.113.9, 127.0.0.1");
  });
});
