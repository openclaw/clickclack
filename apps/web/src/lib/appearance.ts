import { api, apiWithTimeout } from "./api";
import { getEmbedHostThemeMode } from "./embed-theme";
import type { AppearancePreferences, AppearancePreferencesPatch, User } from "./types";

export type ColorMode = "light" | "dark" | "system";
export type BoardTheme = "signal" | "ember" | "moss" | "iris";
export type MessageLayout = "standard" | "outlined";
export type Density = "comfortable" | "compact";

const COLOR_MODE_STORAGE_KEY = "clickclack:color-mode:v1";
const BOARD_THEME_STORAGE_KEY = "clickclack:board-theme:v1";
const MESSAGE_LAYOUT_STORAGE_KEY = "clickclack:message-layout:v1";
const DENSITY_STORAGE_KEY = "clickclack:density:v1";
const APPEARANCE_CACHE_USER_STORAGE_KEY = "clickclack:appearance-user:v1";

const DEFAULT_COLOR_MODE = "system";
const DEFAULT_BOARD_THEME = "signal";
const DEFAULT_MESSAGE_LAYOUT = "standard";
const DEFAULT_DENSITY = "comfortable";

export const COLOR_MODES: { id: ColorMode; label: string }[] = [
  { id: "light", label: "Light" },
  { id: "dark", label: "Dark" },
  { id: "system", label: "System" },
];

export const BOARD_THEMES: { id: BoardTheme; label: string; blurb: string }[] = [
  { id: "signal", label: "Signal", blurb: "Porcelain board, electric cyan" },
  { id: "ember", label: "Ember", blurb: "Warm paper, ember coral" },
  { id: "moss", label: "Moss", blurb: "Sage plate, verdant green" },
  { id: "iris", label: "Iris", blurb: "Violet plate, twilight iris" },
];

export const MESSAGE_LAYOUTS: { id: MessageLayout; label: string; blurb: string }[] = [
  { id: "standard", label: "Standard", blurb: "Compact messages with activity attached" },
  {
    id: "outlined",
    label: "Outlined chains",
    blurb: "Every message outlined; agent activity caps its answer",
  },
];

export const DENSITIES: { id: Density; label: string; blurb: string }[] = [
  {
    id: "comfortable",
    label: "Comfortable",
    blurb: "Roomy rows and full-size avatars",
  },
  {
    id: "compact",
    label: "Compact",
    blurb: "Tighter rows fit more messages on screen",
  },
];

let appearanceSyncUserID = "";
let appearanceWriteQueue = Promise.resolve();
let appearanceRevision = 0;
let appearanceSettledRevision = 0;
let appearanceAccountGeneration = 0;
const migratedAppearanceUsers = new Set<string>();

type AppearanceRequestState = {
  userID: string;
  revision: number;
  settledRevision: number;
  accountGeneration: number;
};

function readCache(key: string): string | null {
  try {
    return window.localStorage.getItem(key);
  } catch {
    return null;
  }
}

function writeCache(key: string, value: string, fallback: string) {
  try {
    if (value === fallback) window.localStorage.removeItem(key);
    else window.localStorage.setItem(key, value);
  } catch {
    return;
  }
}

function selected<T extends string>(key: string, choices: { id: T }[], fallback: T): T {
  const value = readCache(key);
  return choices.find((choice) => choice.id === value)?.id ?? fallback;
}

export function loadColorMode(): ColorMode {
  return selected(COLOR_MODE_STORAGE_KEY, COLOR_MODES, DEFAULT_COLOR_MODE);
}

export function loadBoardTheme(): BoardTheme {
  return selected(BOARD_THEME_STORAGE_KEY, BOARD_THEMES, DEFAULT_BOARD_THEME);
}

export function loadMessageLayout(): MessageLayout {
  return selected(MESSAGE_LAYOUT_STORAGE_KEY, MESSAGE_LAYOUTS, DEFAULT_MESSAGE_LAYOUT);
}

export function loadDensity(): Density {
  return selected(DENSITY_STORAGE_KEY, DENSITIES, DEFAULT_DENSITY);
}

function applyAttribute(name: string, value: string, fallback: string) {
  if (typeof document === "undefined" || !document.documentElement) return;
  if (value === fallback) document.documentElement.removeAttribute(name);
  else document.documentElement.setAttribute(name, value);
}

export function applyColorMode(mode: ColorMode) {
  applyAttribute("data-color-mode", getEmbedHostThemeMode() ?? mode, DEFAULT_COLOR_MODE);
}

function setLocalColorMode(mode: ColorMode) {
  applyColorMode(mode);
  writeCache(COLOR_MODE_STORAGE_KEY, mode, DEFAULT_COLOR_MODE);
}

function setLocalBoardTheme(board: BoardTheme) {
  applyAttribute("data-board", board, DEFAULT_BOARD_THEME);
  writeCache(BOARD_THEME_STORAGE_KEY, board, DEFAULT_BOARD_THEME);
}

function setLocalMessageLayout(layout: MessageLayout) {
  applyAttribute("data-message-layout", layout, DEFAULT_MESSAGE_LAYOUT);
  writeCache(MESSAGE_LAYOUT_STORAGE_KEY, layout, DEFAULT_MESSAGE_LAYOUT);
}

function setLocalDensity(density: Density) {
  applyAttribute("data-density", density, DEFAULT_DENSITY);
  writeCache(DENSITY_STORAGE_KEY, density, DEFAULT_DENSITY);
}

export function setColorMode(mode: ColorMode) {
  setLocalColorMode(mode);
  rememberAppearanceCacheUser();
  queueAppearancePatch({ color_mode: mode === DEFAULT_COLOR_MODE ? "" : mode });
}

export function setBoardTheme(board: BoardTheme) {
  setLocalBoardTheme(board);
  rememberAppearanceCacheUser();
  queueAppearancePatch({ board_theme: board === DEFAULT_BOARD_THEME ? "" : board });
}

export function setMessageLayout(layout: MessageLayout) {
  setLocalMessageLayout(layout);
  rememberAppearanceCacheUser();
  queueAppearancePatch({
    message_layout: layout === DEFAULT_MESSAGE_LAYOUT ? "" : layout,
  });
}

export function setDensity(density: Density) {
  setLocalDensity(density);
  rememberAppearanceCacheUser();
  queueAppearancePatch({ density: density === DEFAULT_DENSITY ? "" : density });
}

function serializeAppearancePreferences(): AppearancePreferences {
  const colorMode = loadColorMode();
  const boardTheme = loadBoardTheme();
  const messageLayout = loadMessageLayout();
  const density = loadDensity();
  return {
    color_mode: colorMode === DEFAULT_COLOR_MODE ? "" : colorMode,
    board_theme: boardTheme === DEFAULT_BOARD_THEME ? "" : boardTheme,
    message_layout: messageLayout === DEFAULT_MESSAGE_LAYOUT ? "" : messageLayout,
    density: density === DEFAULT_DENSITY ? "" : density,
  };
}

function applyServerPreferences(preferences: AppearancePreferences) {
  setLocalColorMode(preferences.color_mode || DEFAULT_COLOR_MODE);
  setLocalBoardTheme(preferences.board_theme || DEFAULT_BOARD_THEME);
  setLocalMessageLayout(preferences.message_layout || DEFAULT_MESSAGE_LAYOUT);
  setLocalDensity(preferences.density || DEFAULT_DENSITY);
}

export async function requestCurrentUser(init: RequestInit = {}): Promise<{ user: User }> {
  const requestState: AppearanceRequestState = {
    userID: appearanceSyncUserID,
    revision: appearanceRevision,
    settledRevision: appearanceSettledRevision,
    accountGeneration: appearanceAccountGeneration,
  };
  const data = await apiWithTimeout<{ user: User }>("/api/me", init);
  init.signal?.throwIfAborted();
  reconcileAppearancePreferences(data.user, requestState);
  return data;
}

function reconcileAppearancePreferences(user: User, requestState: AppearanceRequestState) {
  if (appearanceSyncUserID && requestState.userID !== appearanceSyncUserID) {
    return;
  }

  const sameUser = appearanceSyncUserID === user.id;
  if (
    sameUser &&
    (requestState.accountGeneration !== appearanceAccountGeneration ||
      requestState.revision !== appearanceRevision ||
      requestState.revision !== requestState.settledRevision)
  ) {
    return;
  }

  if (!sameUser) {
    appearanceAccountGeneration += 1;
    appearanceRevision = 0;
    appearanceSettledRevision = 0;
  }
  appearanceSyncUserID = user.id;
  const cacheUserID = readCache(APPEARANCE_CACHE_USER_STORAGE_KEY);

  if (user.appearance_preferences !== undefined) {
    applyServerPreferences(user.appearance_preferences);
    rememberAppearanceCacheUser();
    return;
  }

  if (cacheUserID && cacheUserID !== user.id) {
    applyServerPreferences({});
    rememberAppearanceCacheUser();
    return;
  }

  rememberAppearanceCacheUser();
  if (migratedAppearanceUsers.has(user.id)) return;
  migratedAppearanceUsers.add(user.id);

  const preferences = serializeAppearancePreferences();
  const patch = Object.fromEntries(
    Object.entries(preferences).filter(([, value]) => value !== ""),
  ) as AppearancePreferencesPatch;
  queueAppearancePatch(patch);
}

function queueAppearancePatch(patch: AppearancePreferencesPatch) {
  const userID = appearanceSyncUserID;
  if (!userID || Object.keys(patch).length === 0) return;
  const revision = ++appearanceRevision;
  const accountGeneration = appearanceAccountGeneration;
  appearanceWriteQueue = appearanceWriteQueue.then(async () => {
    if (appearanceSyncUserID !== userID || appearanceAccountGeneration !== accountGeneration) {
      return;
    }
    try {
      const data = await api<{ user: User }>("/api/me", {
        method: "PATCH",
        body: JSON.stringify({ appearance_preferences: patch }),
      });
      if (
        appearanceSyncUserID !== userID ||
        appearanceAccountGeneration !== accountGeneration ||
        data.user.id !== userID
      ) {
        return;
      }
      appearanceSettledRevision = Math.max(appearanceSettledRevision, revision);
      if (appearanceRevision === revision) {
        applyServerPreferences(data.user.appearance_preferences ?? {});
        rememberAppearanceCacheUser();
      }
    } catch {
      // The local cache remains active; a later change or reload can retry.
      if (appearanceSyncUserID === userID && appearanceAccountGeneration === accountGeneration) {
        appearanceSettledRevision = Math.max(appearanceSettledRevision, revision);
      }
    }
  });
}

function rememberAppearanceCacheUser() {
  if (appearanceSyncUserID) writeCache(APPEARANCE_CACHE_USER_STORAGE_KEY, appearanceSyncUserID, "");
}

export function initAppearance() {
  applyColorMode(loadColorMode());
  applyAttribute("data-board", loadBoardTheme(), DEFAULT_BOARD_THEME);
  applyAttribute("data-message-layout", loadMessageLayout(), DEFAULT_MESSAGE_LAYOUT);
  applyAttribute("data-density", loadDensity(), DEFAULT_DENSITY);
}
