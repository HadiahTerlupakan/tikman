import { afterEach, describe, expect, it } from "vitest";
import dayjs from "dayjs";
import "dayjs/locale/zh-cn";
import { formatAgo, formatUptime } from "./acsFormat";

describe("acsFormat", () => {
  afterEach(() => {
    dayjs.locale("en");
  });

  // A dependency switched dayjs's global locale to Chinese on production.
  it("says how long ago in Indonesian whatever the global locale", () => {
    dayjs.locale("zh-cn");
    const fiveMinutesAgo = dayjs().subtract(5, "minute").toISOString();
    expect(formatAgo(fiveMinutesAgo)).toBe("5 menit yang lalu");
  });

  it("spells uptime in days, hours and minutes", () => {
    expect(formatUptime(3780)).toBe("1 jam 3 menit");
    expect(formatUptime(90_060)).toBe("1 hari 1 jam 1 menit");
    expect(formatUptime(undefined)).toBe("—");
  });
});
