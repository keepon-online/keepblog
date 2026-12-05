import { ref, type Ref } from "vue";
import { ElMessageBox } from "element-plus";
import { message } from "@/utils/message";
import {
  parseMarkdownWithFrontMatter,
  sanitizeFilename,
  stringifyMarkdownWithFrontMatter,
  type FrontMatter
} from "@/utils/frontMatter";

/**
 * .md 导入导出。
 *
 * 导入：解析 Front Matter，把标题、摘要、标签、分类、系列、封面填进空着的字段
 * （不覆盖作者已填写的内容），正文整体替换。
 * 导出：把元数据写回 Front Matter，与导入互为往返。
 */
export function useMdIO(options: {
  ruleForm: Ref<any>;
  /** 分类 id → 名称（导出用） */
  categoryName: (id: any) => string;
  /** 分类名称 → id（导入用），找不到返回 undefined */
  findCategoryId: (name: string) => any;
  /** 文章发布时间（秒），导出的 date 取它 */
  publishTime: () => number;
  /** 返回 false 表示正文暂时不能改写（AI 续写进行中） */
  canWrite: () => boolean;
}) {
  const mdFileInputRef = ref<HTMLInputElement | null>(null);

  const triggerImportMd = () => {
    mdFileInputRef.value?.click();
  };

  // 把 Front Matter 里的元数据填进空着的字段，返回填了哪些
  const applyFrontMatter = (fm: FrontMatter): string[] => {
    const f = options.ruleForm.value;
    const filled: string[] = [];
    const text = (key: string) => {
      const value = fm[key];
      return typeof value === "string" ? value.trim() : "";
    };

    if (!f.title && text("title")) {
      f.title = text("title");
      filled.push("标题");
    }
    if (!f.summary && text("description")) {
      f.summary = text("description");
      filled.push("摘要");
    }
    if (!f.series && text("series")) {
      f.series = text("series");
      filled.push("系列");
    }
    if (!f.coverImage && text("cover")) {
      f.coverImage = text("cover");
      filled.push("封面");
    }
    if (Array.isArray(fm.tags)) {
      const added = fm.tags.filter(tag => tag && !f.tags.includes(tag));
      if (added.length > 0) {
        f.tags.push(...added);
        filled.push(`${added.length} 个标签`);
      }
    }
    const categoryName = text("category");
    const categoryId = categoryName
      ? options.findCategoryId(categoryName)
      : undefined;
    if (!f.categoryId && categoryId) {
      f.categoryId = categoryId;
      filled.push("分类");
    }
    return filled;
  };

  const importText = (raw: string) => {
    const { frontMatter, body } = parseMarkdownWithFrontMatter(raw);
    const filled = applyFrontMatter(frontMatter);
    options.ruleForm.value.postContent = body;
    message(
      filled.length > 0
        ? `Markdown 已导入，并填入${filled.join("、")}`
        : "Markdown 内容已成功导入",
      { type: "success" }
    );
  };

  const handleImportMdFile = (event: Event) => {
    const target = event.target as HTMLInputElement;
    const file = target.files?.[0];
    // 先清空选择：同一个文件再次选择时才会触发 change
    target.value = "";
    if (!file) return;
    if (!options.canWrite()) return;

    const reader = new FileReader();
    reader.onload = e => {
      const raw = (e.target?.result as string) || "";
      // 导入会整体替换正文：编辑器里已有内容时先确认
      if (options.ruleForm.value.postContent.trim()) {
        ElMessageBox.confirm(
          "导入会替换当前正文，是否继续？",
          "导入 Markdown",
          { type: "warning", confirmButtonText: "替换正文", cancelButtonText: "取消" }
        )
          .then(() => importText(raw))
          .catch(() => {});
        return;
      }
      importText(raw);
    };
    reader.readAsText(file, "UTF-8");
  };

  const handleExportMd = () => {
    const f = options.ruleForm.value;
    const frontMatter: FrontMatter = {
      title: f.title || "未命名博文",
      date: new Date(options.publishTime() * 1000).toISOString()
    };
    if (f.summary) frontMatter.description = f.summary;
    if (f.tags?.length) frontMatter.tags = f.tags;
    const categoryName = options.categoryName(f.categoryId);
    if (categoryName) frontMatter.category = categoryName;
    if (f.series) frontMatter.series = f.series;
    if (f.coverImage) frontMatter.cover = f.coverImage;

    const blob = new Blob(
      [stringifyMarkdownWithFrontMatter(frontMatter, f.postContent || "")],
      { type: "text/markdown;charset=utf-8" }
    );
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = `${sanitizeFilename(f.title || "post", 30)}.md`;
    a.click();
    URL.revokeObjectURL(url);
    message("Markdown 文件已开始下载", { type: "success" });
  };

  return {
    mdFileInputRef,
    triggerImportMd,
    handleImportMdFile,
    handleExportMd
  };
}
