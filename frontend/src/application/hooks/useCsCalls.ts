import { useQuery } from "@tanstack/react-query";
import { CsCallRepository } from "@/infrastructure/repositories/CsCallRepository";

const repository = new CsCallRepository();

/** Refetched on every call event by useCsStream. */
export const CS_CALLS_KEY = ["cs", "calls"];

/** The WhatsApp call history, newest first, narrowed to a name or number. */
export function useCsCalls(search: string) {
  return useQuery({
    queryKey: [...CS_CALLS_KEY, search],
    queryFn: () => repository.history(search),
  });
}
