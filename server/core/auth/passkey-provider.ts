import { createRetainedSingleflight } from "./singleflight";

const CMDS_ENDPOINT = "https://c-mds.fidoalliance.org/";
const CMDS_TIMEOUT_MS = 5_000;
const ZERO_AAGUID = "00000000-0000-0000-0000-000000000000";

export interface PasskeyProvider {
  name: string;
  icon: string | null;
  icon_dark: string | null;
}

interface CmdsEntry {
  friendlyNames: Record<string, unknown>;
  icon?: unknown;
  iconDark?: unknown;
  providerLogoLight?: unknown;
  providerLogoDark?: unknown;
}

export type CmdsSnapshot = ReadonlyMap<string, CmdsEntry>;

const isRecord = (value: unknown): value is Record<string, unknown> =>
  typeof value === "object" && value !== null && !Array.isArray(value);

const normalizeAaguid = (value: string | undefined): string | undefined => {
  if (!value) return undefined;
  const normalized = value.toLowerCase();
  return normalized === ZERO_AAGUID ? undefined : normalized;
};

/** C-MDS 是按 AAGUID 键控的 JSON；单条坏数据不影响其他凭据的展示。 */
export const parseCmdsSnapshot = (value: unknown): CmdsSnapshot => {
  if (!isRecord(value)) throw new Error("Invalid C-MDS response");

  const snapshot = new Map<string, CmdsEntry>();
  for (const [aaguid, entry] of Object.entries(value)) {
    const normalized = normalizeAaguid(aaguid);
    if (!normalized || !isRecord(entry) || !isRecord(entry.friendlyNames)) {
      continue;
    }
    snapshot.set(normalized, {
      friendlyNames: entry.friendlyNames,
      icon: entry.icon,
      iconDark: entry.iconDark,
      providerLogoLight: entry.providerLogoLight,
      providerLogoDark: entry.providerLogoDark,
    });
  }
  return snapshot;
};

// 仅输出到静态 <img src> 图片上下文，不 inline / v-html；允许白名单栅格图像与 base64 SVG。
const safeDataImage = (value: unknown): value is string =>
  typeof value === "string" &&
  /^data:image\/(?:png|jpeg|gif|webp|avif|x-icon|vnd\.microsoft\.icon|svg\+xml);base64,[a-z0-9+/]+={0,2}$/i.test(
    value,
  );

const firstSafeImage = (...values: unknown[]): string | null => {
  for (const value of values) {
    if (safeDataImage(value)) return value;
  }
  return null;
};

const friendlyName = (names: Record<string, unknown>): string | null => {
  for (const locale of ["zh-CN", "en-US"]) {
    const value = names[locale];
    if (typeof value === "string" && value.trim()) return value.trim();
  }
  return null;
};

export const findCmdsProvider = (
  snapshot: CmdsSnapshot,
  aaguid: string | undefined,
): PasskeyProvider | null => {
  const normalized = normalizeAaguid(aaguid);
  const entry = normalized ? snapshot.get(normalized) : undefined;
  if (!entry) return null;

  const name = friendlyName(entry.friendlyNames);
  if (!name) return null;
  return {
    name,
    icon: firstSafeImage(entry.icon, entry.providerLogoLight),
    icon_dark: firstSafeImage(
      entry.iconDark,
      entry.icon,
      entry.providerLogoDark,
    ),
  };
};

const fetchCmdsSnapshot = async (): Promise<CmdsSnapshot> => {
  const controller = new AbortController();
  const timeout = setTimeout(() => controller.abort(), CMDS_TIMEOUT_MS);
  try {
    const response = await fetch(CMDS_ENDPOINT, {
      headers: { accept: "application/json" },
      signal: controller.signal,
    });
    if (!response.ok) throw new Error("C-MDS request failed");
    return parseCmdsSnapshot(await response.json());
  } finally {
    clearTimeout(timeout);
  }
};

// 只在管理列表请求中触发；成功缓存整个解析结果，失败后由下一次请求重试。
const loadCmdsSnapshot = createRetainedSingleflight(fetchCmdsSnapshot);

/** 网络、超时、解析失败均降级为 null，绝不让 C-MDS 阻断凭据管理列表。 */
export const getPasskeyProvider = async (
  aaguid: string | undefined,
): Promise<PasskeyProvider | null> => {
  if (!normalizeAaguid(aaguid)) return null;
  try {
    return findCmdsProvider(await loadCmdsSnapshot(), aaguid);
  } catch {
    return null;
  }
};
