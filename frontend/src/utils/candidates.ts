/**
 * AI 候选行解析工具。
 *
 * 标题/标签这类"按行返回若干候选"的生成任务共用同一套后处理：
 * 按行拆分、去掉行首的项目符号或编号、去空、截前 limit 条。
 */

export function parseCandidateLines(text: string, limit: number): string[] {
  return text
    .split("\n")
    .map(x => x.replace(/^[-*\d.、\s]+/, "").trim())
    .filter(Boolean)
    .slice(0, limit);
}
