import { Alert, Form, Input, Modal } from "antd";
import type { AcsPppoeChange, AcsWan } from "@/domain/entities";
import { useAcsSetPppoe } from "@/application/hooks/useAcsDevices";
import { announceError, announceResult } from "./announceResult";

export function AcsPppoeModal(props: {
  deviceId: string;
  wan: AcsWan;
  onClose: () => void;
}) {
  const { wan, onClose } = props;
  const [form] = Form.useForm<{ username: string; password?: string }>();
  const setPppoe = useAcsSetPppoe(props.deviceId);

  const submit = (v: { username: string; password?: string }) => {
    // Any write to the connection restarts PPP on ZTE: an unchanged form
    // would drop the customer for nothing.
    if (v.username === wan.username && !v.password) {
      onClose();
      return;
    }
    const change: AcsPppoeChange = { path: wan.path, username: v.username };
    if (v.password) change.password = v.password;
    setPppoe.mutate(change, {
      onSuccess: (res) => {
        announceResult(res, "Akun PPPoE dikirim ke ONT");
        onClose();
      },
      onError: announceError,
    });
  };

  return (
    <Modal
      open
      title="Ubah PPPoE"
      okText="Simpan"
      cancelText="Batal"
      confirmLoading={setPppoe.isPending}
      onOk={() => form.submit()}
      onCancel={onClose}
    >
      <Alert
        type="warning"
        showIcon
        style={{ marginBottom: 16 }}
        message="Pelanggan terputus sampai PPPoE tersambung dengan akun ini. Pastikan akun sudah ada di RADIUS."
      />
      <Form
        form={form}
        layout="vertical"
        initialValues={{ username: wan.username }}
        onFinish={submit}
      >
        <Form.Item
          label="User PPPoE"
          name="username"
          rules={[
            { required: true, max: 64, message: "1–64 karakter" },
            { pattern: /^[\x21-\x7e]*$/, message: "Tanpa spasi" },
          ]}
        >
          <Input />
        </Form.Item>
        <Form.Item
          label="Password PPPoE"
          name="password"
          extra="Kosongkan jika password tidak diubah."
          rules={[{ max: 64, message: "Paling banyak 64 karakter" }]}
        >
          <Input.Password autoComplete="new-password" />
        </Form.Item>
      </Form>
    </Modal>
  );
}
