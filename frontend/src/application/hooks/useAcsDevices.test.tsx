import { describe, expect, it, vi } from "vitest";
import { act, renderHook } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import type { ReactNode } from "react";

const { parameters } = vi.hoisted(() => ({
  parameters: vi.fn(async () => []),
}));

vi.mock("@/infrastructure/repositories", () => ({
  AcsDeviceRepository: class {
    parameters = parameters;
  },
}));

import { useAcsParameters } from "./useAcsDevices";

// "Baca ulang semua parameter" invalidates the table at once, before acsd has
// read the ONT; without polling the table keeps the old values.
describe("useAcsParameters", () => {
  it("re-reads the stored parameters while the tab is open", async () => {
    vi.useFakeTimers();
    const client = new QueryClient({
      defaultOptions: { queries: { staleTime: 5 * 60_000, retry: false } },
    });
    const wrapper = ({ children }: { children: ReactNode }) => (
      <QueryClientProvider client={client}>{children}</QueryClientProvider>
    );
    renderHook(() => useAcsParameters("d-1", ""), { wrapper });
    await act(async () => {});
    expect(parameters).toHaveBeenCalledTimes(1);
    await act(async () => {
      await vi.advanceTimersByTimeAsync(15_000);
    });
    expect(parameters).toHaveBeenCalledTimes(2);
    vi.useRealTimers();
  });
});
