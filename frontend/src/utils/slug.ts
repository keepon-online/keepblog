/**
 * 文章别名（URL slug）生成工具。
 *
 * 中文标题转拼音、英文原样保留，产出符合后端校验规则
 * `^[a-z0-9]+(?:-[a-z0-9]+)*$` 的小写别名；空格与其余符号一律视为分隔符。
 */
import { pinyin } from "pinyin-pro";

/** 与后端一致的 slug 校验规则：小写字母数字分段、单连字符分隔 */
export const SLUG_RE = /^[a-z0-9]+(?:-[a-z0-9]+)*$/;

/** 生成结果的最大长度，留有余量地低于后端 80 上限 */
const SLUG_MAX_LEN = 60;

const isSingleWordChar = (token: string) => /^[a-z0-9]$/.test(token);
const isPinyinSyllable = (token: string) => /^[a-z0-9]{2,}$/.test(token);

/**
 * 把标题转成 URL 别名：
 * - 汉字按拼音音节以 `-` 连接（Go 并发 → go-bing-fa）
 * - 连续的单个英文字母/数字视为同一个英文单词原样连写并转小写（Hello → hello）
 * - 空格与其余符号都成为分词边界；结果最长 60 字符，超长时回退到连字符边界截断
 * 标题为空或不含可转写内容时返回空串。
 */
export function slugify(title: string): string {
  if (!title) return "";
  const tokens: string[] = pinyin(title, { toneType: "none", type: "array" });

  let raw = "";
  for (const token of tokens) {
    const t = token.toLowerCase();
    if (isPinyinSyllable(t)) {
      // 拼音音节是独立分词，与前文之间补连字符
      raw += "-" + t + "-";
    } else if (isSingleWordChar(t)) {
      // 单个字母/数字属于英文单词（pinyin-pro 对非汉字按字符逐个返回），直接连写
      raw += t;
    } else {
      // 空格与其余符号都作为分词边界
      raw += "-";
    }
  }

  let slug = raw.replace(/-+/g, "-").replace(/^-+/, "");
  if (slug.length > SLUG_MAX_LEN) {
    // 超长时回退到最近一个连字符处截断，避免把音节切一半
    const boundary = slug.lastIndexOf("-", SLUG_MAX_LEN);
    slug = boundary > 0 ? slug.slice(0, boundary) : slug.slice(0, SLUG_MAX_LEN);
  }
  return slug.replace(/-+$/, "");
}
