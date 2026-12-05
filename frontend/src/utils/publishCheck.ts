/**
 * 发文前质量体检：纯规则校验，不发起任何 AI 请求。
 *
 * 供发文助手弹窗的「发文质量与 SEO 体检」页签使用，AI 关闭时同样可用。
 * 各项检查返回统一的 { level, hint } 结果，level 决定图标与配色，hint 直接展示；
 * 综合健康度按各项权重加权到 100 分。
 */
// 别名规则与 utils/slug.ts 的 SLUG_RE 一致。不直接 import：Node 单测按 ESM 裸跑
// src 下的 ts 文件，要求导入带 .ts 扩展名，而 tsc 又禁止这种写法，为保证本模块
// 可独立单测（同 editorMarkdown.ts 的做法），这里复制一份规则并由测试盯住一致性
const SLUG_RE = /^[a-z0-9]+(?:-[a-z0-9]+)*$/;

export type CheckLevel = "ok" | "info" | "warn" | "error";

export interface CheckItemResult {
  level: CheckLevel;
  hint: string;
}

export interface PublishCheckInput {
  title: string;
  summary: string;
  /** 文章别名，空串表示交给服务端自动生成 */
  slug: string;
  /** Markdown 正文 */
  content: string;
}

export interface PublishCheckResults {
  title: CheckItemResult;
  titleSerp: CheckItemResult;
  summary: CheckItemResult;
  slug: CheckItemResult;
  imagesAlt: CheckItemResult;
  headingJump: CheckItemResult;
  internalLinks: CheckItemResult;
  externalLinks: CheckItemResult;
}

// SERP 展示宽度的近似换算：汉字等全角字符计 1，其余字符计 0.5
const CJK_CHAR_RE =
  /[\u1100-\u11ff\u2e80-\u9fff\uac00-\ud7af\uf900-\ufaff\ufe30-\ufe4f\uff00-\uffef]/;

/** 标题在搜索结果里大约超过多少 CJK 等效字符会被截断 */
export const SERP_MAX_WEIGHT = 30;
export const SUMMARY_MIN_LEN = 60;
export const SUMMARY_MAX_LEN = 160;
/** 与后端校验一致：别名最长 80 字符 */
export const SLUG_MAX_LEN = 80;

/** CJK 等效长度：汉字计 1、其它字符计 0.5 */
export function cjkWeightedLength(text: string): number {
  let len = 0;
  for (const ch of text) {
    len += CJK_CHAR_RE.test(ch) ? 1 : 0.5;
  }
  return len;
}

/** 标题基础体检：缺标题、过短、过长 */
export function checkTitleBasic(title: string): CheckItemResult {
  const len = title.length;
  if (len === 0) {
    return { level: "error", hint: "缺少文章标题，必须填写" };
  }
  if (len < 6) {
    return {
      level: "warn",
      hint: "标题偏短（少于6字），不利于搜索引擎收录"
    };
  }
  if (len > 50) {
    return {
      level: "warn",
      hint: "标题略长（超过50字），展示时可能会被省略截断"
    };
  }
  return { level: "ok", hint: "标题长度适中，符合 SEO 最佳实践" };
}

/** 标题 SERP 长度：按 CJK 等效字符估算搜索结果截断风险 */
export function checkTitleSerp(title: string): CheckItemResult {
  const weight = cjkWeightedLength(title);
  if (!title) {
    return { level: "error", hint: "缺少文章标题，无法评估搜索结果展示" };
  }
  if (weight > SERP_MAX_WEIGHT) {
    return {
      level: "warn",
      hint: `标题约 ${Math.round(weight)} 个 CJK 等效字符，超出搜索结果约 30 字的展示宽度，可能被截断`
    };
  }
  return {
    level: "ok",
    hint: `标题约 ${Math.round(weight)} 个 CJK 等效字符，搜索结果内可完整展示`
  };
}

/** 摘要长度：建议 60~160 字；空摘要沿用既有提示文案 */
export function checkSummaryLength(summary: string): CheckItemResult {
  const text = summary.trim();
  if (!text) {
    return {
      level: "warn",
      hint: "未配置文章摘要，前台将自动截取正文首段"
    };
  }
  if (text.length < SUMMARY_MIN_LEN) {
    return {
      level: "warn",
      hint: `摘要偏短（${text.length} 字），建议提炼到 ${SUMMARY_MIN_LEN}~${SUMMARY_MAX_LEN} 字，社交分享卡片展示更完整`
    };
  }
  if (text.length > SUMMARY_MAX_LEN) {
    return {
      level: "warn",
      hint: `摘要偏长（${text.length} 字），建议压缩到 ${SUMMARY_MAX_LEN} 字以内，避免列表页截断`
    };
  }
  return {
    level: "ok",
    hint: "摘要长度适中，有利于社交分享预览与卡片展示"
  };
}

/** 文章别名：留空由服务端自动生成；填写时必须满足后端 slug 规则否则保存会 400 */
export function checkSlugFormat(slug: string): CheckItemResult {
  const text = slug.trim();
  if (!text) {
    return { level: "ok", hint: "别名留空，保存时将由服务端按标题自动生成" };
  }
  if (text.length > SLUG_MAX_LEN) {
    return {
      level: "error",
      hint: `别名为 ${text.length} 字符，超过后端上限 ${SLUG_MAX_LEN}，保存将被拒绝`
    };
  }
  if (!SLUG_RE.test(text)) {
    return {
      level: "error",
      hint: "别名仅允许小写字母、数字与单连字符分段（如 go-concurrency-101），保存将被拒绝"
    };
  }
  return { level: "ok", hint: `公开链接为 /post/${text}，符合 URL 规范` };
}

/** 统计正文中缺失 alt 的图片（`![](` 形式）数量 */
export function countImagesMissingAlt(content: string): number {
  const matches = content.match(/!\[\s*\]\(/g);
  return matches ? matches.length : 0;
}

export function checkImagesAlt(content: string): CheckItemResult {
  const missing = countImagesMissingAlt(content);
  if (missing > 0) {
    return {
      level: "warn",
      hint: `检测到 ${missing} 张图片未填写 alt 描述，不利于无障碍访问与图片搜索收录`
    };
  }
  return { level: "ok", hint: "图片均已填写 alt 描述" };
}

export interface HeadingJump {
  /** 跳跃前的标题级别（h1 记 1） */
  from: number;
  /** 跳跃后的标题级别 */
  to: number;
}

/**
 * 查找标题层级跳跃（如 h1 → h3）。
 * 围栏代码块内的 `#` 注释行不是标题，扫描时跳过。
 */
export function findHeadingJump(content: string): HeadingJump | null {
  const lines = content.split(/\r?\n/);
  let inFence = false;
  let prevLevel = 0;
  for (const line of lines) {
    if (/^\s*(```|~~~)/.test(line)) {
      inFence = !inFence;
      continue;
    }
    if (inFence) continue;
    const heading = line.match(/^(#{1,6})\s/);
    if (!heading) continue;
    const level = heading[1].length;
    if (prevLevel > 0 && level > prevLevel + 1) {
      return { from: prevLevel, to: level };
    }
    prevLevel = level;
  }
  return null;
}

export function checkHeadingJumps(content: string): CheckItemResult {
  const jump = findHeadingJump(content);
  if (jump) {
    return {
      level: "warn",
      hint: `标题层级从 h${jump.from} 直接跳到 h${jump.to}，建议逐级使用标题，保持文档大纲结构清晰`
    };
  }
  return { level: "ok", hint: "标题层级逐级递进，文档大纲结构良好" };
}

/** 统计站内链接数量（`](/…)` 形式） */
export function countInternalLinks(content: string): number {
  const matches = content.match(/\]\((\/[^)\s]*)/g);
  return matches ? matches.length : 0;
}

/** 统计外部链接数量（`](http(s)://…)` 形式） */
export function countExternalLinks(content: string): number {
  const matches = content.match(/\]\((https?:\/\/[^)\s]*)/g);
  return matches ? matches.length : 0;
}

export function checkInternalLinks(content: string): CheckItemResult {
  const count = countInternalLinks(content);
  if (count === 0) {
    // 仅提示不扣error：短讯、随笔类文章本来就没有站内可链内容
    return { level: "info", hint: "未检测到站内链接，考虑添加相关文章链接改善内链结构" };
  }
  return {
    level: "ok",
    hint: `包含 ${count} 个站内链接，内链结构良好`
  };
}

export function checkExternalLinks(content: string): CheckItemResult {
  const count = countExternalLinks(content);
  if (count === 0) {
    return { level: "ok", hint: "未包含外部链接" };
  }
  return {
    level: "info",
    hint: `包含 ${count} 个外部链接，建议为重要来源标注出处`
  };
}

/** 一次性跑完所有纯规则检查 */
export function runPublishChecks(
  input: PublishCheckInput
): PublishCheckResults {
  return {
    title: checkTitleBasic(input.title),
    titleSerp: checkTitleSerp(input.title),
    summary: checkSummaryLength(input.summary),
    slug: checkSlugFormat(input.slug),
    imagesAlt: checkImagesAlt(input.content),
    headingJump: checkHeadingJumps(input.content),
    internalLinks: checkInternalLinks(input.content),
    externalLinks: checkExternalLinks(input.content)
  };
}

export interface PublishScoreInput {
  checks: PublishCheckResults;
  /** 分类与标签完备度，由组件按表单状态判定（ok 或 warn） */
  taxonomyLevel: CheckLevel;
  /** 是否自定义了封面；未配置时前台有星空兜底，给固定基础分 */
  coverConfigured: boolean;
  /** 正文字数（去空白） */
  wordCount: number;
  /** 未声明语言的代码块数量 */
  unlabeledCodeBlocks: number;
}

/**
 * 综合健康度：各项权重合计 100。
 * 纯规则项（图片 alt、标题层级、别名）不满足不给分，站内链接缺失仅少量扣分。
 */
export function computePublishHealthScore(input: PublishScoreInput): number {
  const c = input.checks;
  let score = 0;
  score += c.title.level === "ok" ? 15 : c.title.level === "warn" ? 8 : 0;
  score += c.titleSerp.level === "ok" ? 10 : 4;
  score += c.summary.level === "ok" ? 15 : 7;
  score += input.taxonomyLevel === "ok" ? 10 : 5;
  score += 10; // 封面：自定义或星空兜底均可接受，恒给基础分
  score += input.unlabeledCodeBlocks === 0 ? 8 : 0;
  score += input.wordCount >= 100 ? 7 : 0;
  score += c.slug.level === "ok" ? 10 : 0;
  score += c.imagesAlt.level === "ok" ? 5 : 0;
  score += c.headingJump.level === "ok" ? 5 : 0;
  score += c.internalLinks.level === "ok" ? 5 : 2;
  return Math.min(100, score);
}
