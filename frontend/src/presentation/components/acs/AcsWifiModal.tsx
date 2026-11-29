import { Form, Input, Modal, Switch } from "antd";
import type { AcsWifi, AcsWifiChange } from "@/domain/entities";
import { useAcsSetWifi } from "@/application/hooks/useAcsDevices";
import { announceError, announceResult } from "./announceResult";

const OPEN_SECURITY = "Basic";

interface Values {
  ssid: string;
  password?: string;
  enabled: boolean;
}

// Only what changed is sent: an untouched SSID is not rewritten on the CPE.
function changeFrom(wifi: AcsWifi, v: Values): AcsWifiChange {
  const change: AcsWifiChange = {};
  if (v.ssid !== wifi.ssid) change.ssid = v.ssid;
  if (v.password) change.password = v.password;
  if (v.enabled !== wifi.enabled) change.enabled = v.enabled;
  return change;
}

export function AcsWifiModal(props: {
  deviceId: string;
  wifi: AcsWifi;
  onClose: () => void;
}) {
  const { wifi, onClose } = props;
  const [form] = Form.useForm<Values>();
  const setWifi = useAcsSetWifi(props.deviceId);
  const open = wifi.security === OPEN_SECURITY;

  const submit = (v: Values) => {
    const change = changeFrom(wifi, v);
    if (Object.keys(change).length === 0) {
      onClose();
      return;
    }
    setWifi.mutate(
      { index: wifi.index, change },
      {
        onSuccess: (res) => {
          announceResult(res, "Perubahan WiFi dikirim ke ONT");
          onClose();
        },
        onError: announceError,
      },
    );
  };

  return (
    <Modal
      open
      title={`Ubah WiFi ${wifi.index} (${wifi.band})`}
      okText="Simpan"
      cancelText="Batal"
      confirmLoading={setWifi.isPending}
      onOk={() => form.submit()}
      onCancel={onClose}
    >
      <Form
        form={form}
        layout="vertical"
        initialValues={{ ssid: wifi.ssid, enabled: wifi.enabled }}
        onFinish={submit}
      >
        <Form.Item
          label="Nama WiFi (SSID)"
          name="ssid"
          rules={[{ required: true, max: 32, message: "1–32 karakter" }]}
        >
          <Input />
        </Form.Item>
        <Form.Item
          label="Password baru"
          name="password"
          extra={
            open
              ? "SSID ini tanpa keamanan WPA; password tidak bisa diatur dari sini."
              : "Kosongkan jika password tidak diubah."
          }
          rules={[
            { min: 8, max: 63, message: "8–63 karakter" },
            {
              pattern: /^[\x20-\x7e]*$/,
              message: "Hanya huruf, angka dan simbol biasa",
            },
          ]}
        >
          <Input.Password disabled={open} autoComplete="new-password" />
        </Form.Item>
        <Form.Item label="Aktif" name="enabled" valuePropName="checked">
          <Switch />
        </Form.Item>
      </Form>
    </Modal>
  );
}
