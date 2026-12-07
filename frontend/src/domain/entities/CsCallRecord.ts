export type CsCallDirection = "in" | "out";

export type CsCallStatus =
  | "ringing"
  | "answered"
  | "completed"
  | "missed"
  | "rejected"
  | "unanswered"
  | "failed";

/** One WhatsApp voice call on a CS number, as the call history keeps it. */
export interface CsCallRecord {
  id: string;
  waAccountId: string;
  callId: string;
  direction: CsCallDirection;
  status: CsCallStatus;
  /** Digits with the country code, no plus sign. */
  phone: string;
  customerName?: string;
  conversationId?: string;
  agentName?: string;
  startedAt: string;
  answeredAt?: string;
  endedAt?: string;
}

/** The call history, and the labels of the numbers that can take calls. */
export interface CsCallHistory {
  calls: CsCallRecord[];
  callAccounts: string[];
}
