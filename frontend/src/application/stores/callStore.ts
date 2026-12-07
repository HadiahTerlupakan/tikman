import { create } from "zustand";
import { persist } from "zustand/middleware";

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

/** A call nobody answered, kept until a CS deals with it. */
export interface MissedCall {
  callId: string;
  accountId: string;
  phone?: string;
  name?: string;
  conversationId?: string;
  at: number;
}

/** How many missed calls are kept; older ones fall off. */
const MAX_MISSED = 50;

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
  /** Newest first. */
  missed: MissedCall[];
  apply: (event: CallEvent) => void;
  claim: (callId: string) => void;
  /** A call this browser has just placed. */
  dial: (call: Omit<CsCall, "mine" | "outgoing" | "answeredAt">) => void;
  clear: () => void;
  dismissMissed: (callId: string) => void;
  clearMissed: () => void;
}

/**
 * The one call this browser is ringing for or on. One at a time, because the
 * wa process holds one call per number and declines the rest as busy.
 *
 * shortcut: missed calls live in this browser only (localStorage), and only
 * the ones it was open to hear ring. A shared call history needs the calls
 * stored server-side.
 */
export const useCallStore = create<CallState>()(
  persist(
    (set, get) => ({
      call: null,
      ended: null,
      missed: [],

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
            const missed = event.call_state === "missed" && !call.outgoing;
            set({
              call: null,
              ended: { callId: id, missed },
              missed: missed
                ? [
                    {
                      callId: id,
                      accountId: call.accountId,
                      phone: call.phone,
                      name: call.name,
                      conversationId: call.conversationId,
                      at: Date.now(),
                    },
                    ...get().missed,
                  ].slice(0, MAX_MISSED)
                : get().missed,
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

      dismissMissed: (callId) =>
        set({ missed: get().missed.filter((m) => m.callId !== callId) }),

      clearMissed: () => set({ missed: [] }),
    }),
    // Only the missed list: a call that was ringing when the page closed is
    // over by the time it reopens.
    {
      name: "cs-missed-calls",
      partialize: (state) => ({ missed: state.missed }),
    },
  ),
);
