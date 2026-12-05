/**
 * 文本区间定位工具。
 *
 * AI 结果回写与校对高亮都依赖"某段原文在文档里的位置"，而生成要花几十秒、
 * 期间文档可能变化，所以位置不能直接复用，需要按原文重新校验或定位。
 */

export interface DocRange {
  from: number;
  to: number;
}

/** 找出 needle 在 text 里的全部不重叠出现位置，按出现顺序返回 */
export function findAll(text: string, needle: string): DocRange[] {
  const ranges: DocRange[] = [];
  if (!needle) return ranges;
  let from = text.indexOf(needle);
  while (from !== -1) {
    ranges.push({ from, to: from + needle.length });
    from = text.indexOf(needle, from + needle.length);
  }
  return ranges;
}

export type ApplyTarget =
  /** 快照区间里的原文未变，直接应用 */
  | { kind: "exact"; from: number; to: number }
  /** 原文位置变了，但在全篇唯一匹配，按新位置应用 */
  | { kind: "relocated"; from: number; to: number }
  /** 找不到或有多处匹配，需作者决定 */
  | { kind: "unresolved"; matches: number };

/**
 * 校验请求时快照的选区在当前文档里是否仍然有效。
 *
 * 区间内还是原来那段文字才算有效；否则按原文在全篇找，唯一匹配则重新定位，
 * 零处或多处匹配都算无法定位，交由调用方提示。
 */
export function resolveApplyRange(
  doc: string,
  range: DocRange | null | undefined,
  original: string
): ApplyTarget {
  if (!range || !original) {
    return { kind: "exact", from: range?.from ?? 0, to: range?.to ?? 0 };
  }
  const { from, to } = range;
  if (from >= 0 && from <= to && to <= doc.length && doc.slice(from, to) === original) {
    return { kind: "exact", from, to };
  }
  const matches = findAll(doc, original);
  if (matches.length === 1) {
    return { kind: "relocated", from: matches[0].from, to: matches[0].to };
  }
  return { kind: "unresolved", matches: matches.length };
}

/**
 * 从若干候选区间里挑出一组互不重叠的区间（按起点排序后贪心保留）。
 * 一键采纳时两处建议可能覆盖同一段文字，重叠的后到的放弃。
 */
export function pickNonOverlapping<T extends DocRange>(ranges: T[]): T[] {
  const sorted = [...ranges].sort((a, b) => a.from - b.from || a.to - b.to);
  const picked: T[] = [];
  let lastEnd = -1;
  for (const range of sorted) {
    if (range.from >= lastEnd) {
      picked.push(range);
      lastEnd = range.to;
    }
  }
  return picked;
}
