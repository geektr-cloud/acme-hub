import { normalizeCidr, parseCidr } from "cidr-tools";

export type NormalizeCidrListResult = {
  /** 规范化后的网络地址，保持首次出现顺序并去重。 */
  values: string[];
  /** 无法解析的条目在输入数组中的下标。 */
  invalidIndices: number[];
};

/**
 * 把单条来源地址解析成规范网络地址：裸 IP 补 /32 或 /128，网段归一到网络起点。
 * 非法输入返回 null。
 */
export function normalizeSourceCidr(input: string): string | null {
  const value = input.trim();
  if (!value) return null;

  try {
    const parsed = parseCidr(value);
    const normalized = normalizeCidr(value);
    return parsed.prefixPresent ? normalized : `${normalized}/${parsed.prefix}`;
  } catch {
    return null;
  }
}

/** 批量规范化来源 CIDR，返回有效值（去重）与非法条目下标。 */
export function normalizeCidrList(
  input: readonly string[],
): NormalizeCidrListResult {
  const values: string[] = [];
  const invalidIndices: number[] = [];
  const seen = new Set<string>();

  input.forEach((raw, index) => {
    const normalized = normalizeSourceCidr(raw);
    if (normalized === null) {
      invalidIndices.push(index);
      return;
    }
    if (seen.has(normalized)) return;
    seen.add(normalized);
    values.push(normalized);
  });

  return { values, invalidIndices };
}

/**
 * 判断来源 IP 是否命中允许列表。
 *
 * - 空列表表示不限制来源。
 * - 列表非空时，缺失/非法来源 IP、未命中、以及任意一条持久化规则非法都 fail closed。
 */
export function isSourceAllowed(
  allowCidrs: readonly string[] | null | undefined,
  sourceIp: string | null | undefined,
): boolean {
  if (allowCidrs == null) return false;
  if (allowCidrs.length === 0) return true;

  const ip = sourceIp?.trim();
  if (!ip) return false;

  let source: ReturnType<typeof parseCidr>;
  try {
    source = parseCidr(ip);
  } catch {
    return false;
  }
  // 来源必须是单个地址，不接受 CIDR 或带端口的字符串。
  if (source.prefixPresent) return false;

  let matched = false;
  for (const rule of allowCidrs) {
    let network: ReturnType<typeof parseCidr>;
    try {
      network = parseCidr(rule);
    } catch {
      // 持久化配置损坏时拒绝服务，而不是静默放宽权限。
      return false;
    }
    if (network.version !== source.version) continue;
    if (source.start >= network.start && source.end <= network.end) {
      matched = true;
    }
  }

  return matched;
}
