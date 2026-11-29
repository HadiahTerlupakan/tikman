import {
  Alert,
  Checkbox,
  Form,
  Input,
  InputNumber,
  Modal,
  Radio,
  Switch,
} from "antd";
import type { AcsSummary, AcsWan } from "@/domain/entities";
import {
  useAcsAddWan,
  useAcsUpdateWan,
} from "@/application/hooks/useAcsDevices";
import { announceError, announceResult } from "./announceResult";
import {
  NEW_WAN,
  SERVICES,
  dnsRule,
  ipv4Rules,
  mtuRule,
  nameRule,
  specFrom,
  valuesFrom,
  vlanRule,
  type WanValues,
} from "./wanForm";

const VLAN_MAX = 4094;
const PRIORITY_MAX = 7;
const TEXT_MAX = 64;

function bindOptions(summary: AcsSummary) {
  const lan = Array.from({ length: summary.lanPorts }, (_, i) => ({
    label: `LAN${i + 1}`,
    value: `LAN${i + 1}`,
  }));
  const ssid = summary.wifi.map((w) => ({
    label: `${w.ssid} (SSID${w.index})`,
    value: `SSID${w.index}`,
  }));
  return [...lan, ...ssid];
}

function PppoeFields(props: { isEdit: boolean }) {
  const { isEdit } = props;
  return (
    <>
      <Form.Item
        label="User PPPoE"
        name="username"
        rules={[
          { required: true, max: TEXT_MAX, message: "1–64 karakter" },
          { pattern: /^[\x21-\x7e]*$/, message: "Tanpa spasi" },
        ]}
      >
        <Input />
      </Form.Item>
      <Form.Item
        label="Password PPPoE"
        name="password"
        extra={isEdit ? "Kosongkan jika password tidak diubah." : undefined}
        rules={[{ required: !isEdit, max: TEXT_MAX, message: "1–64 karakter" }]}
      >
        <Input.Password autoComplete="new-password" />
      </Form.Item>
    </>
  );
}

function StaticFields() {
  return (
    <>
      <Form.Item label="IP" name="ip" rules={ipv4Rules}>
        <Input />
      </Form.Item>
      <Form.Item label="Netmask" name="mask" rules={ipv4Rules}>
        <Input />
      </Form.Item>
      <Form.Item label="Gateway" name="gateway" rules={ipv4Rules}>
        <Input />
      </Form.Item>
    </>
  );
}

function dnsHelp(currentDns?: string[]) {
  if (!currentDns) return "Kosongkan untuk DNS dari server.";
  return (
    <>
      <div>Kosongkan agar DNS tidak diubah</div>
      <div>Sekarang: {currentDns.join(", ") || "dari server"}</div>
    </>
  );
}

// currentDns is set only on edit, where an empty field leaves DNS unchanged.
function RouteFields(props: { isPppoe: boolean; currentDns?: string[] }) {
  const { isPppoe, currentDns } = props;
  const isEdit = currentDns !== undefined;
  const addressing = Form.useWatch("addressing");
  return (
    <>
      <Form.Item label="NAT" name="nat" valuePropName="checked">
        <Switch />
      </Form.Item>
      {isPppoe ? (
        <PppoeFields isEdit={isEdit} />
      ) : (
        <Form.Item label="Alamat" name="addressing">
          <Radio.Group optionType="button">
            <Radio value="dhcp">DHCP</Radio>
            <Radio value="static">Statis</Radio>
          </Radio.Group>
        </Form.Item>
      )}
      {!isPppoe && addressing === "static" && <StaticFields />}
      <Form.Item
        label="DNS"
        name="dns"
        extra={dnsHelp(currentDns)}
        rules={[dnsRule]}
      >
        <Input placeholder="8.8.8.8, 1.1.1.1" />
      </Form.Item>
    </>
  );
}

function IdentityFields(props: { isEdit: boolean }) {
  return (
    <>
      <Form.Item label="Jenis" name="type">
        <Radio.Group optionType="button" disabled={props.isEdit}>
          <Radio value="pppoe">PPPoE</Radio>
          <Radio value="ipoe">IPoE</Radio>
        </Radio.Group>
      </Form.Item>
      <Form.Item label="Mode" name="mode">
        <Radio.Group optionType="button" disabled={props.isEdit}>
          <Radio value="route">Route</Radio>
          <Radio value="bridge">Bridge</Radio>
        </Radio.Group>
      </Form.Item>
      <Form.Item
        label="Nama koneksi"
        name="name"
        rules={[
          { required: true, max: TEXT_MAX, message: "1–64 karakter" },
          { pattern: /^[\x20-\x7e]*$/, message: "Hanya karakter biasa" },
          nameRule,
        ]}
      >
        <Input />
      </Form.Item>
      <Form.Item label="Aktif" name="enabled" valuePropName="checked">
        <Switch />
      </Form.Item>
    </>
  );
}

function LinkFields(props: { tr069Vlans: string[] }) {
  return (
    <>
      <Form.Item
        label="VLAN"
        name="vlanId"
        extra="0 = tanpa VLAN"
        rules={[
          { type: "number", min: 0, max: VLAN_MAX, message: "0–4094" },
          vlanRule(props.tr069Vlans),
        ]}
      >
        <InputNumber precision={0} />
      </Form.Item>
      <Form.Item
        label="Prioritas 802.1p"
        name="priority"
        rules={[{ type: "number", min: 0, max: PRIORITY_MAX, message: "0–7" }]}
      >
        <InputNumber precision={0} />
      </Form.Item>
      <Form.Item label="Layanan" name="service">
        <Radio.Group optionType="button" options={SERVICES} />
      </Form.Item>
    </>
  );
}

export function AcsWanModal(props: {
  deviceId: string;
  summary: AcsSummary;
  // Absent when adding a connection.
  wan?: AcsWan;
  onClose: () => void;
}) {
  const { summary, wan, onClose } = props;
  const isEdit = wan !== undefined;
  const [form] = Form.useForm<WanValues>();
  const add = useAcsAddWan(props.deviceId);
  const update = useAcsUpdateWan(props.deviceId);
  const mutation = isEdit ? update : add;
  const type = Form.useWatch("type", form);
  const mode = Form.useWatch("mode", form);
  const tr069Vlans = summary.wan.filter((w) => w.tr069).map((w) => w.vlan);

  const submit = (v: WanValues) =>
    mutation.mutate(specFrom(v, wan?.path), {
      onSuccess: (res) => {
        announceResult(res, "Koneksi dikirim ke ONT");
        onClose();
      },
      onError: announceError,
    });

  return (
    <Modal
      open
      title={isEdit ? `Ubah koneksi ${wan.name}` : "Tambah koneksi"}
      okText="Simpan"
      cancelText="Batal"
      confirmLoading={mutation.isPending}
      onOk={() => form.submit()}
      onCancel={onClose}
    >
      {isEdit && (
        <Alert
          type="warning"
          showIcon
          style={{ marginBottom: 16 }}
          message="Layanan di koneksi ini putus sebentar saat perubahan diterapkan."
        />
      )}
      <Form
        form={form}
        layout="vertical"
        initialValues={wan ? valuesFrom(wan) : NEW_WAN}
        onFinish={submit}
      >
        <IdentityFields isEdit={isEdit} />
        <LinkFields tr069Vlans={tr069Vlans} />
        {mode === "route" && (
          <RouteFields isPppoe={type === "pppoe"} currentDns={wan?.dns} />
        )}
        <Form.Item
          label="MTU"
          name="mtu"
          extra="0 = bawaan (1492 PPPoE, 1500 IPoE)"
          rules={[mtuRule]}
        >
          <InputNumber precision={0} />
        </Form.Item>
        <Form.Item label="Port" name="bind">
          <Checkbox.Group options={bindOptions(summary)} />
        </Form.Item>
      </Form>
    </Modal>
  );
}
