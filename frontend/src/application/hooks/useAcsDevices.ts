import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { AcsDeviceRepository } from "@/infrastructure/repositories";
import type {
  AcsAction,
  AcsPppoeChange,
  AcsWifiChange,
} from "@/domain/entities";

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

export function useAcsSetWifi(id: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (v: { index: number; change: AcsWifiChange }) =>
      repository.setWifi(id, v.index, v.change),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: deviceKey(id) }),
  });
}

export function useAcsSetPppoe(id: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (change: AcsPppoeChange) => repository.setPppoe(id, change),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: deviceKey(id) }),
  });
}
