import { beforeEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { App } from "antd";
import type { CsCallHistory, WaAccount } from "@/domain/entities";
import { useCallStore } from "@/application/stores/callStore";
import { CallsPane } from "../CallsPane";

const { history, dial } = vi.hoisted(() => ({
  history: vi.fn<() => { data?: CsCallHistory }>(),
  dial: vi.fn(),
}));
vi.mock("@/application/hooks/useCsCalls", () => ({
  useCsCalls: () => history(),
}));

vi.mock("@/infrastructure/repositories/CsCallRepository", () => ({
  CsCallRepository: class {
    dial = dial;
  },
}));

const account = (id: string, label: string): WaAccount => ({
  id,
  label,
  status: "connected",
  createdAt: "",
  updatedAt: "",
});

const missed = {
  id: "row-1",
  waAccountId: "acc-2",
  callId: "A1",
  direction: "in" as const,
  status: "missed" as const,
  phone: "628111",
  customerName: "Budi",
  startedAt: new Date().toISOString(),
};

function renderPane(accounts: WaAccount[]) {
  return render(
    <MemoryRouter>
      <App>
        <CallsPane accounts={accounts} />
      </App>
    </MemoryRouter>,
  );
}

describe("CallsPane", () => {
  beforeEach(() => {
    dial.mockReset();
    useCallStore.setState({ call: null, ended: null, missed: [] });
  });

  it("lists the history with the missed call in red wording", () => {
    history.mockReturnValue({ data: { calls: [missed], callAccounts: [] } });
    renderPane([account("acc-1", "CS")]);

    expect(screen.getByText("Budi")).toBeInTheDocument();
    expect(screen.getByText("Tak terjawab")).toBeInTheDocument();
    // No number takes calls, so nothing offers to call.
    expect(screen.getByText("Telepon belum aktif")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Telepon Budi" })).toBeNull();
  });

  it("calls back from the number the customer called, then hands the call to the dock", async () => {
    history.mockReturnValue({
      data: { calls: [missed], callAccounts: ["cadangan", "cs2"] },
    });
    dial.mockResolvedValue({ callId: "OUT1", phone: "628111" });
    renderPane([account("acc-1", "Cadangan"), account("acc-2", "CS2")]);

    fireEvent.click(screen.getByRole("button", { name: "Telepon Budi" }));

    await waitFor(() => expect(dial).toHaveBeenCalledWith("acc-2", "628111"));
    await waitFor(() =>
      expect(useCallStore.getState().call).toMatchObject({
        callId: "OUT1",
        accountId: "acc-2",
        name: "Budi",
        mine: true,
        outgoing: true,
      }),
    );
  });

  it("dials a typed number from the first number that can call", async () => {
    history.mockReturnValue({ data: { calls: [], callAccounts: ["CS"] } });
    dial.mockResolvedValue({ callId: "OUT2", phone: "6281234567890" });
    renderPane([account("acc-1", "CS")]);

    fireEvent.change(screen.getByLabelText("Nomor yang ditelepon"), {
      target: { value: "0812 3456 7890" },
    });
    fireEvent.click(screen.getByRole("button", { name: /Telepon/ }));

    await waitFor(() =>
      expect(dial).toHaveBeenCalledWith("acc-1", "0812 3456 7890"),
    );
  });
});
