import type { Workspace } from "./types";

export type AccountSettingsSectionId = "profile" | "appearance" | "notifications" | "bots";

type AccountSettingsSection = {
  id: AccountSettingsSectionId;
  label: string;
};

export const ACCOUNT_SETTINGS_SECTIONS: AccountSettingsSection[] = [
  { id: "profile", label: "Profile" },
  { id: "appearance", label: "Appearance" },
  { id: "notifications", label: "Notifications" },
  { id: "bots", label: "My bots" },
];

export const DEFAULT_ACCOUNT_SETTINGS_SECTION: AccountSettingsSectionId = "profile";

type WorkspaceSettingsSectionId = "overview" | "members" | "bots" | "integrations";

export type WorkspaceSettingsSection = {
  id: WorkspaceSettingsSectionId;
  slug: string;
  label: string;
  icon: string[];
  managersOnly?: boolean;
};

export const WORKSPACE_SETTINGS_SECTIONS: WorkspaceSettingsSection[] = [
  {
    id: "overview",
    slug: "overview",
    label: "Overview",
    icon: [
      "M12 15a3 3 0 1 0 0-6 3 3 0 0 0 0 6Z",
      "M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 0 1-4 0v-.09a1.65 1.65 0 0 0-1-1.51 1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1 0-4h.09a1.65 1.65 0 0 0 1.51-1 1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 0 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1Z",
    ],
  },
  {
    id: "members",
    slug: "members",
    label: "Members",
    icon: [
      "M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2",
      "M9 11a4 4 0 1 0 0-8 4 4 0 0 0 0 8Z",
      "M22 21v-2a4 4 0 0 0-3-3.87",
      "M16 3.13a4 4 0 0 1 0 7.75",
    ],
  },
  {
    id: "bots",
    slug: "bots",
    label: "Bots & agents",
    icon: [
      "M12 8V4H8",
      "M5 4h14a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2Z",
      "M2 14h2",
      "M20 14h2",
      "M15 13v2",
      "M9 13v2",
    ],
  },
  {
    id: "integrations",
    slug: "integrations",
    label: "Integrations",
    icon: ["M9 2v6", "M15 2v6", "M12 17v5", "M5 8h14l-1 7a4 4 0 0 1-4 4h-4a4 4 0 0 1-4-4L5 8Z"],
  },
];

export const DEFAULT_WORKSPACE_SETTINGS_SECTION: WorkspaceSettingsSectionId = "overview";

export function isSettingsWorkspaceCurrent(
  workspace: Workspace,
  currentWorkspaceID?: string | null,
): boolean {
  if (!currentWorkspaceID) return false;
  return workspace.id === currentWorkspaceID || workspace.route_id === currentWorkspaceID;
}

export function defaultSettingsWorkspace(
  workspaces: readonly Workspace[],
  currentWorkspaceID?: string | null,
): Workspace | null {
  const current = workspaces.find((workspace) =>
    isSettingsWorkspaceCurrent(workspace, currentWorkspaceID),
  );
  return current ?? workspaces[0] ?? null;
}

export function workspaceSettingsPath(workspaceID: string, slug?: string): string {
  const base = `/app/${workspaceID}/settings`;
  return slug ? `${base}/${slug}` : base;
}
