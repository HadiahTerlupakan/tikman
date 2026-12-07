import { beforeEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen } from "@testing-library/react";
import type { CsCallHistory, CsCallRecord } from "@/domain/entities";
import { useCallStore } from "@/application/stores/callStore";
import { CallBell } from "../CallBell";
import { openMissedCalls } from "../callSummary";

const { history } = vi.hoisted(() => ({
  history: vi.fn<() => { data?: CsCallHistory }>(),
}));
vi.mock("@/application/hooks/useCsCalls", () => ({
  useCsCalls: () => history(),
}));

let seq = 0;
const call = (over: Partial<CsCallRecord>): CsCallRecord => ({
  id: `row-${++seq}`,
  waAccountId: "acc-1",
  callId: `C${seq}`,
  direction: "in",
  status: "missed",
  phone: "628111",
  startedAt: new Date().toISOString(),
  ...over,
});

describe("openMissedCalls", () => {
  it("counts a missed call until a later call to that number gets through", () => {
    // Newest first, as the history comes.
    const calls = [
      call({ phone: "628222" }),
      call({ phone: "628111", direction: "out", status: "completed" }),
      call({ phone: "628111" }),
      call({ phone: "628333", status: "rejected" }),
    ];
    expect(openMissedCalls(calls).map((c) => c.phone)).toEqual(["628222"]);
  });

  it("does not let an unanswered call back clear the missed one", () => {
    const calls = [call({ direction: "out", status: "unanswered" }), call({})];
    expect(openMissedCalls(calls)).toHaveLength(1);
  });
});

describe("CallBell", () => {
  beforeEach(() => useCallStore.setState({ call: null, ended: null }));

  it("counts the open missed calls from the shared history and lists the latest", () => {
    history.mockReturnValue({
      data: {
        calls: [
          call({ customerName: "Budi", conversationId: "conv-1" }),
          call({ phone: "628999", customerName: "Siti", status: "completed" }),
        ],
      },
    });
    const onOpen = vi.fn();
    render(<CallBell onOpen={onOpen} onSeeAll={vi.fn()} />);
    expect(screen.getByText("1")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Panggilan WhatsApp" }));
    expect(screen.getByText("Siti")).toBeInTheDocument();
    fireEvent.click(screen.getByText("Budi"));
    expect(onOpen).toHaveBeenCalledWith("conv-1");
  });

  it("opens the Panggilan tab from the panel", () => {
    history.mockReturnValue({ data: { calls: [] } });
    const onSeeAll = vi.fn();
    render(<CallBell onOpen={vi.fn()} onSeeAll={onSeeAll} />);
    fireEvent.click(screen.getByRole("button", { name: "Panggilan WhatsApp" }));
    fireEvent.click(screen.getByText("Lihat riwayat panggilan"));
    expect(onSeeAll).toHaveBeenCalled();
  });
});
