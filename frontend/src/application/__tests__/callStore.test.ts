import { beforeEach, describe, expect, it } from "vitest";
import { useCallStore } from "../stores/callStore";

const ring = (id: string, account = "acc-1") =>
  useCallStore.getState().apply({
    call_id: id,
    call_state: "ringing",
    wa_account_id: account,
    phone: "628111",
    sender_name: "Budi",
  });

describe("callStore", () => {
  beforeEach(() => useCallStore.setState({ call: null, ended: null }));

  it("rings with who is calling", () => {
    ring("A1");
    expect(useCallStore.getState().call).toMatchObject({
      callId: "A1",
      accountId: "acc-1",
      phone: "628111",
      name: "Budi",
      mine: false,
    });
  });

  it("shows another CS's answer without making the call mine", () => {
    ring("A1");
    useCallStore
      .getState()
      .apply({ call_id: "A1", call_state: "answered", agent: "Rina" });
    expect(useCallStore.getState().call).toMatchObject({
      agent: "Rina",
      mine: false,
    });
  });

  it("keeps the call this CS is on when another number rings", () => {
    ring("A1");
    useCallStore.getState().claim("A1");
    ring("B2", "acc-2");
    expect(useCallStore.getState().call?.callId).toBe("A1");
  });

  it("ends only the call it names, and says whether it was missed", () => {
    ring("A1");
    useCallStore.getState().apply({ call_id: "OLD", call_state: "ended" });
    expect(useCallStore.getState().call?.callId).toBe("A1");

    useCallStore.getState().apply({ call_id: "A1", call_state: "missed" });
    expect(useCallStore.getState().call).toBeNull();
    expect(useCallStore.getState().ended).toEqual({
      callId: "A1",
      missed: true,
    });
  });

  it("ignores a claim for a call that is no longer ringing", () => {
    ring("A1");
    useCallStore.getState().claim("B2");
    expect(useCallStore.getState().call?.mine).toBe(false);
  });

  it("holds a dialled call as this browser's from the start, never as missed", () => {
    useCallStore
      .getState()
      .dial({ callId: "OUT1", accountId: "acc-1", phone: "628111" });
    expect(useCallStore.getState().call).toMatchObject({
      mine: true,
      outgoing: true,
    });

    // Another customer ringing must not replace the call this CS placed.
    ring("B2");
    expect(useCallStore.getState().call?.callId).toBe("OUT1");

    useCallStore.getState().apply({ call_id: "OUT1", call_state: "missed" });
    expect(useCallStore.getState().call).toBeNull();
    expect(useCallStore.getState().ended).toEqual({
      callId: "OUT1",
      missed: false,
    });
  });
});
