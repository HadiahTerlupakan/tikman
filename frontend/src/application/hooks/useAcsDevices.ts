import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { AcsDeviceRepository } from "@/infrastructure/repositories";
import type { AcsAction } from "@/domain/entities";

const repository = new AcsDeviceRepository();

const devicesKey = ["acs", "devices"] as const;
const deviceKey = (id: string) => ["acs", "device", id] as const;

export function useAcsDevices() {
  return useQuery({
    queryKey: devicesKey,
    queryFn: () => repository.list(),
    refetchInterval: 30_000,
  });
}

// Faster than the list, so a refresh or reboot shows its task finishing.
export function useAcsDevice(id: string) {
  return useQuery({
    queryKey: deviceKey(id),
    queryFn: () => repository.get(id),
    refetchInterval: 15_000,
  });
}

export function useAcsParameters(id: string, prefix: string) {
  return useQuery({
    queryKey: ["acs", "device", id, "parameters", prefix],
    queryFn: () => repository.parameters(id, prefix),
  });
}

export function useAcsAction(id: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (action: AcsAction) => repository.act(id, action),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: deviceKey(id) }),
  });
}
