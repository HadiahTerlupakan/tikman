import { Tag } from "antd";

export function OnlineTag({ online }: { online: boolean }) {
  return online ? (
    <Tag color="green">Online</Tag>
  ) : (
    <Tag color="default">Offline</Tag>
  );
}
