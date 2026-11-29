import { apiClient } from "../http/apiClient";
import { API_ENDPOINTS } from "../http/endpoints";
import type {
  AcsAction,
  AcsActionResult,
  AcsDeviceDetail,
  AcsDeviceRow,
  AcsParameter,
  AcsWanSpec,
  AcsWifiChange,
} from "@/domain/entities";

export class AcsDeviceRepository {
  async list(): Promise<AcsDeviceRow[]> {
    return (await apiClient.get(API_ENDPOINTS.ACS_DEVICES)).data;
  }

  async get(id: string): Promise<AcsDeviceDetail> {
    return (await apiClient.get(API_ENDPOINTS.ACS_DEVICE_BY_ID(id))).data;
  }

  async parameters(id: string, prefix: string): Promise<AcsParameter[]> {
    return (
      await apiClient.get(API_ENDPOINTS.ACS_DEVICE_PARAMETERS(id), {
        params: { prefix },
      })
    ).data;
  }

  async act(id: string, action: AcsAction): Promise<AcsActionResult> {
    return (await apiClient.post(API_ENDPOINTS.ACS_DEVICE_ACTION(id, action)))
      .data;
  }

  async setWifi(
    id: string,
    index: number,
    change: AcsWifiChange,
  ): Promise<AcsActionResult> {
    return (
      await apiClient.post(API_ENDPOINTS.ACS_DEVICE_WIFI(id, index), change)
    ).data;
  }

  async addWan(id: string, spec: AcsWanSpec): Promise<AcsActionResult> {
    return (await apiClient.post(API_ENDPOINTS.ACS_DEVICE_WAN(id), spec)).data;
  }

  async updateWan(id: string, spec: AcsWanSpec): Promise<AcsActionResult> {
    return (await apiClient.put(API_ENDPOINTS.ACS_DEVICE_WAN(id), spec)).data;
  }

  async deleteWan(id: string, path: string): Promise<AcsActionResult> {
    return (
      await apiClient.delete(API_ENDPOINTS.ACS_DEVICE_WAN(id), {
        params: { path },
      })
    ).data;
  }
}
