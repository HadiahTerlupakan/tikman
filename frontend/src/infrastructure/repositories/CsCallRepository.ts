import type { CsCallHistory } from "@/domain/entities";
import { apiClient } from "../http/apiClient";
import { API_ENDPOINTS } from "../http/endpoints";

/** Answers, places, declines and ends WhatsApp voice calls. The audio itself
 * goes over a WebSocket (see infrastructure/call/callAudio.ts), not here. */
export class CsCallRepository {
  async history(search: string): Promise<CsCallHistory> {
    const { data } = await apiClient.get<CsCallHistory>(
      API_ENDPOINTS.CS_CALLS,
      {
        params: search ? { search } : undefined,
      },
    );
    return data;
  }

  /** Rings phone from the number accountId. The call is the caller's from the
   * start; the answer carries the id to open its audio with. */
  async dial(
    accountId: string,
    phone: string,
  ): Promise<{ callId: string; phone: string }> {
    const { data } = await apiClient.post<{ callId: string; phone: string }>(
      API_ENDPOINTS.CS_CALLS,
      { accountId, phone },
    );
    return data;
  }

  async answer(callId: string, accountId: string): Promise<void> {
    await apiClient.post(API_ENDPOINTS.CS_CALL_ACTION(callId, "answer"), {
      accountId,
    });
  }

  async reject(callId: string, accountId: string): Promise<void> {
    await apiClient.post(API_ENDPOINTS.CS_CALL_ACTION(callId, "reject"), {
      accountId,
    });
  }

  async hangup(callId: string, accountId: string): Promise<void> {
    await apiClient.post(API_ENDPOINTS.CS_CALL_ACTION(callId, "hangup"), {
      accountId,
    });
  }
}
