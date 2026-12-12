import { afterEach, describe, expect, it, vi } from "vitest";

import { api } from "./api";

afterEach(() => vi.unstubAllGlobals());

describe("API client", () => {
  it("includes cookies on authenticated requests", async () => {
    const fetch = vi.fn().mockResolvedValue(
      new Response(JSON.stringify({ id: "u1", email: "person@example.test", name: "Person" }), {
        status: 200,
      }),
    );
    vi.stubGlobal("fetch", fetch);

    await expect(api.currentUser()).resolves.toMatchObject({ id: "u1" });

    expect(fetch.mock.calls[0][1]).toMatchObject({ credentials: "include" });
  });

  it("shows the API error message", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        new Response(JSON.stringify({ error: "Authentication required." }), { status: 401 }),
      ),
    );

    await expect(api.currentUser()).rejects.toThrow("Authentication required.");
  });
});
