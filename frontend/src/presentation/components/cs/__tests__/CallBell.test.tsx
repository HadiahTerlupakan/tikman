import { beforeEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen } from "@testing-library/react";
import { CallBell } from "../CallBell";
import { useCallStore } from "@/application/stores/callStore";

const missed = (callId: string, conversationId?: string) => ({
  callId,
  accountId: "acc-1",
  phone: "628111",
  name: `Pelanggan ${callId}`,
  conversationId,
  at: Date.now(),
});

describe("CallBell", () => {
  beforeEach(() =>
    useCallStore.setState({
      call: null,
      ended: null,
      missed: [missed("A1", "conv-1"), missed("B2")],
    }),
  );

  it("counts the missed calls and opens the caller's chat", () => {
    const onOpen = vi.fn();
    render(<CallBell onOpen={onOpen} onSeeAll={vi.fn()} />);
    expect(screen.getByText("2")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Panggilan WhatsApp" }));
    expect(screen.getByText("Pelanggan A1")).toBeInTheDocument();
    // Only a caller with a thread can be opened.
    const open = screen.getAllByRole("button", { name: "Buka chat" });
    expect(open).toHaveLength(1);
    fireEvent.click(open[0]);
    expect(onOpen).toHaveBeenCalledWith("conv-1");
  });

  it("drops a call from the list once dismissed", () => {
    render(<CallBell onOpen={vi.fn()} onSeeAll={vi.fn()} />);
    fireEvent.click(screen.getByRole("button", { name: "Panggilan WhatsApp" }));
    fireEvent.click(
      screen.getAllByRole("button", { name: "Hapus dari daftar" })[0],
    );
    expect(useCallStore.getState().missed.map((m) => m.callId)).toEqual(["B2"]);
  });
});
