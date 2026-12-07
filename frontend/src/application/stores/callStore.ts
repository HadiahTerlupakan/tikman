import { create } from "zustand";

/** One WhatsApp voice call as the CS browsers see it. */
export interface CsCall {
  callId: string;
  accountId: string;
  phone?: string;
  name?: string;
  conversationId?: string;
  /** Who answered, once somebody has. */
  agent?: string;
  /** This browser answered it, or placed it. */
  mine: boolean;
  /** This browser placed it: it rings the customer, not the CS. */
  outgoing?: boolean;
  answeredAt?: number;
}

/** A call event as it arrives on the CS stream. */
export interface CallEvent {
  call_id?: string;
  call_state?: string;
  wa_account_id?: string;
  phone?: string;
  sender_name?: string;
  conversation_id?: string;
  agent?: string;
}

interface CallState {
  call: CsCall | null;
  /** The last call that ended, so the dock can say how it ended. */
  ended: { callId: string; missed: boolean } | null;
  apply: (event: CallEvent) => void;
  claim: (callId: string) => void;
  /** A call this browser has just placed. */
  dial: (call: Omit<CsCall, "mine" | "outgoing" | "answeredAt">) => void;
  clear: () => void;
}

/**
 * The one call this browser is ringing for or on. One at a time, because the
 * wa process holds one call per number and declines the rest as busy.
 */
export const useCallStore = create<CallState>()((set, get) => ({
  call: null,
  ended: null,

  apply: (event) => {
    const { call } = get();
    const id = event.call_id;
    if (!id) return;
    switch (event.call_state) {
      case "ringing":
        // A call this CS is already on outranks a ring from another number.
        if (call?.mine) return;
        set({
          call: {
            callId: id,
            accountId: event.wa_account_id ?? "",
            phone: event.phone,
            name: event.sender_name,
            conversationId: event.conversation_id,
            mine: false,
          },
          ended: null,
        });
        return;
      case "answered":
        if (call?.callId !== id) return;
        set({
          call: { ...call, agent: event.agent, answeredAt: Date.now() },
        });
        return;
      case "ended":
      case "missed": {
        if (call?.callId !== id) return;
        set({
          call: null,
          ended: {
            callId: id,
            missed: event.call_state === "missed" && !call.outgoing,
          },
        });
      }
    }
  },

  claim: (callId) => {
    const { call } = get();
    if (call?.callId === callId) set({ call: { ...call, mine: true } });
  },

  dial: (call) =>
    set({ call: { ...call, mine: true, outgoing: true }, ended: null }),

  clear: () => set({ call: null }),
}));
