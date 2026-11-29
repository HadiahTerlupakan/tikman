import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { AcsDeviceRepository } from "@/infrastructure/repositories";
import type { AcsAction, AcsWanSpec, AcsWifiChange } from "@/domain/entities";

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
    // A re-read lands seconds after the click that invalidated this table.
    refetchInterval: 15_000,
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

export function useAcsAddWan(id: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (spec: AcsWanSpec) => repository.addWan(id, spec),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: deviceKey(id) }),
  });
}

export function useAcsUpdateWan(id: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (spec: AcsWanSpec) => repository.updateWan(id, spec),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: deviceKey(id) }),
  });
}

export function useAcsDeleteWan(id: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (path: string) => repository.deleteWan(id, path),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: deviceKey(id) }),
  });
}
