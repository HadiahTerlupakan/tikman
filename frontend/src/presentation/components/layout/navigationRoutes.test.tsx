import { describe, expect, it } from "vitest";
import { UserRole } from "@/domain/entities";
import { buildNavigationRoutes } from "./navigationRoutes";

const paths = (role?: UserRole) =>
  buildNavigationRoutes(role).map((route) => route.path);

describe("buildNavigationRoutes", () => {
  it("lists VPN, so the page is reachable without typing its URL", () => {
    // The VPN entry was once added to a sidebar component nothing rendered,
    // which left the page invisible to every operator.
    expect(paths(UserRole.ADMIN)).toContain("/vpn");
    expect(paths(UserRole.VIEWER)).toContain("/vpn");
  });

  it("lists MikroTik for every role, since reading routers is open to all", () => {
    expect(paths(UserRole.ADMIN)).toContain("/routers");
    expect(paths(UserRole.TECHNICIAN)).toContain("/routers");
    expect(paths(UserRole.VIEWER)).toContain("/routers");
  });

  it("lists Switch right after MikroTik for every role", () => {
    for (const role of [UserRole.ADMIN, UserRole.VIEWER]) {
      const all = paths(role);
      expect(all[all.indexOf("/routers") + 1]).toBe("/switches");
    }
  });

  it("lists ACS right after ONT Monitoring for every role", () => {
    for (const role of [UserRole.ADMIN, UserRole.VIEWER, UserRole.CS]) {
      const all = paths(role);
      expect(all[all.indexOf("/onts") + 1]).toBe("/acs");
    }
  });

  it("shows Users only to an admin", () => {
    expect(paths(UserRole.ADMIN)).toContain("/users");
    expect(paths(UserRole.TECHNICIAN)).not.toContain("/users");
    expect(paths(undefined)).not.toContain("/users");
  });

  it("shows Settings only to an admin, since it holds credentials", () => {
    expect(paths(UserRole.ADMIN)).toContain("/settings");
    expect(paths(UserRole.TECHNICIAN)).not.toContain("/settings");
    expect(paths(undefined)).not.toContain("/settings");
  });

  it("shows Laporan Grafik Harian only to an admin, whose API alone serves it", () => {
    expect(paths(UserRole.ADMIN)).toContain("/graph-reports");
    expect(paths(UserRole.TECHNICIAN)).not.toContain("/graph-reports");
    expect(paths(UserRole.CS)).not.toContain("/graph-reports");
  });

  it("keeps the CS inbox away from a viewer, who is 403'd inside it", () => {
    expect(paths(UserRole.CS)).toContain("/cs");
    expect(paths(UserRole.TECHNICIAN)).toContain("/cs");
    expect(paths(UserRole.ADMIN)).toContain("/cs");
    expect(paths(UserRole.VIEWER)).not.toContain("/cs");
  });

  it("lists Kinerja CS for everyone who can open the inbox", () => {
    expect(paths(UserRole.CS)).toContain("/cs-performance");
    expect(paths(UserRole.TECHNICIAN)).toContain("/cs-performance");
    expect(paths(UserRole.ADMIN)).toContain("/cs-performance");
    expect(paths(UserRole.VIEWER)).not.toContain("/cs-performance");
  });

  it("lists Grup WA for everyone who can open the inbox", () => {
    expect(paths(UserRole.CS)).toContain("/cs-groups");
    expect(paths(UserRole.TECHNICIAN)).toContain("/cs-groups");
    expect(paths(UserRole.ADMIN)).toContain("/cs-groups");
    expect(paths(UserRole.VIEWER)).not.toContain("/cs-groups");
  });

  it("gives every entry a path and a name", () => {
    for (const route of buildNavigationRoutes(UserRole.ADMIN)) {
      expect(route.path).toMatch(/^\//);
      expect(route.name.length).toBeGreaterThan(0);
    }
  });

  it("offers the network map to the roles that may see plant", () => {
    // Checking the name and path are on the *same* entry, not just that both
    // strings appear somewhere in the menu — a route renamed to "Peta
    // Jaringan" at the wrong path would otherwise still pass.
    const route = buildNavigationRoutes(UserRole.TECHNICIAN).find(
      (r) => r.name === "Peta Jaringan",
    );
    expect(route?.path).toBe("/network-map");
  });
});
