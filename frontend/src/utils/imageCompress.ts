/**
 * 图片上传前的压缩。
 *
 * 手机照片、截图动辄几 MB，原样上传既慢又拖慢文章页。这里在上传前用 Canvas 把
 * 图片等比缩到最长边不超过 1920、转成 WebP，并顺手按 EXIF 方向摆正
 * （部分浏览器解码时不自动应用方向，不摆正的话照片会横着存）。
 *
 * 几类图片故意不压：GIF（会丢动画）、本来就不大的 PNG（多为小图标与线条截图，
 * 有损压缩反而糊字）、以及压完并不比原图小的——这些一律原样上传。
 */

export interface CompressOptions {
  /** 最长边上限，超过则等比缩小 */
  maxEdge?: number;
  /** 有损压缩质量（0~1），只对会转 WebP 的类型生效 */
  quality?: number;
}

export interface CompressResult {
  file: File;
  /** 输出图片的像素尺寸（未压缩时为原图尺寸，取不到时为 0） */
  width: number;
  height: number;
  /** 压缩后体积相对原图的比例，0.4 表示省了 60%；未压缩为 1 */
  sizeRatio: number;
  /** 是否真的做了压缩 */
  compressed: boolean;
}

/** PNG 超过这个体积才值得转 WebP */
const PNG_COMPRESS_THRESHOLD = 512 * 1024;

/** 等比缩放：最长边不超过 maxEdge，本来就小则尺寸不变 */
export function fitWithin(
  width: number,
  height: number,
  maxEdge: number
): { width: number; height: number } {
  if (maxEdge <= 0 || width <= 0 || height <= 0) {
    return { width, height };
  }
  const longest = Math.max(width, height);
  if (longest <= maxEdge) {
    return { width, height };
  }
  const scale = maxEdge / longest;
  // 至少 1 像素，避免细长图缩成 0
  return {
    width: Math.max(1, Math.round(width * scale)),
    height: Math.max(1, Math.round(height * scale))
  };
}

/**
 * 决定一张图怎么处理。
 * - skip：原样上传
 * - image/webp：转 WebP（JPEG、BMP 等有损来源用常规质量；大 PNG 用高质量，尽量少糊字）
 */
export function pickOutputType(
  file: Pick<File, "type" | "size">,
  webpEncodeSupported: boolean
): { type: "skip" } | { type: "image/webp"; quality: number } {
  const mime = (file.type || "").toLowerCase();
  const isPng = mime === "image/png";
  // 只认得出类型、且后端允许的位图格式才压；其余（GIF、WebP、SVG、未知类型）原样
  const compressible =
    mime === "image/jpeg" ||
    mime === "image/jpg" ||
    mime === "image/bmp" ||
    (isPng && file.size > PNG_COMPRESS_THRESHOLD);
  if (!compressible || !webpEncodeSupported) {
    return { type: "skip" };
  }
  return { type: "image/webp", quality: isPng ? 0.92 : 0.85 };
}

/** 压缩后的文件名：换掉扩展名，原名里的非法字符一并处理 */
export function outputFilename(name: string, mime: string): string {
  const ext = mime === "image/webp" ? "webp" : (mime.split("/")[1] || "bin").replace("jpeg", "jpg");
  const base = (name || "image")
    .replace(/\.[^.]*$/, "")
    .replace(/[\\/:*?"<>|\u0000-\u001f]/g, " ")
    .replace(/\s+/g, " ")
    .trim();
  return `${base || "image"}.${ext}`;
}

let webpEncodeSupported: boolean | null = null;

/** 浏览器能否把 Canvas 编码成 WebP（Safari 14 之前不能） */
export function supportsWebpEncode(): boolean {
  if (webpEncodeSupported != null) return webpEncodeSupported;
  try {
    const canvas = document.createElement("canvas");
    canvas.width = 1;
    canvas.height = 1;
    webpEncodeSupported = canvas.toDataURL("image/webp").startsWith("data:image/webp");
  } catch {
    webpEncodeSupported = false;
  }
  return webpEncodeSupported;
}

function loadImage(file: File): Promise<{ width: number; height: number; draw: (ctx: CanvasRenderingContext2D) => void }> {
  return new Promise((resolve, reject) => {
    // createImageBitmap 能显式按 EXIF 方向解码；不支持时退回 <img>
    if (typeof createImageBitmap === "function") {
      createImageBitmap(file, { imageOrientation: "from-image" } as ImageBitmapOptions)
        .then(bitmap =>
          resolve({
            width: bitmap.width,
            height: bitmap.height,
            draw: ctx => ctx.drawImage(bitmap, 0, 0, bitmap.width, bitmap.height)
          })
        )
        .catch(() => resolve(loadViaImageElement(file)));
      return;
    }
    resolve(loadViaImageElement(file));
  });
}

function loadViaImageElement(file: File): Promise<{ width: number; height: number; draw: (ctx: CanvasRenderingContext2D) => void }> {
  return new Promise((resolve, reject) => {
    const url = URL.createObjectURL(file);
    const img = new Image();
    img.onload = () => {
      URL.revokeObjectURL(url);
      resolve({
        width: img.naturalWidth,
        height: img.naturalHeight,
        // 现代浏览器把 <img> 画到 Canvas 时会按 EXIF 方向摆正
        draw: ctx => ctx.drawImage(img, 0, 0, img.naturalWidth, img.naturalHeight)
      });
    };
    img.onerror = () => {
      URL.revokeObjectURL(url);
      reject(new Error("无法解码图片"));
    };
    img.src = url;
  });
}

function canvasToBlob(canvas: HTMLCanvasElement, type: string, quality: number): Promise<Blob | null> {
  return new Promise(resolve => canvas.toBlob(resolve, type, quality));
}

/**
 * 压缩一张图片。任何一步失败（解码不了、编码结果为空、压完反而更大）都回退为
 * 原样上传——压缩是优化，不该让上传失败。
 */
export async function compressImage(file: File, options: CompressOptions = {}): Promise<CompressResult> {
  const maxEdge = options.maxEdge ?? 1920;
  const plan = pickOutputType(file, supportsWebpEncode());
  if (plan.type === "skip") {
    return { file, width: 0, height: 0, sizeRatio: 1, compressed: false };
  }

  try {
    const source = await loadImage(file);
    const size = fitWithin(source.width, source.height, maxEdge);
    const canvas = document.createElement("canvas");
    canvas.width = size.width;
    canvas.height = size.height;
    const ctx = canvas.getContext("2d");
    if (!ctx) throw new Error("无法创建画布");
    source.draw(ctx);
    // createImageBitmap 的位图用完即释放，大图占的内存不小
    const blob = await canvasToBlob(canvas, plan.type, plan.quality);
    canvas.width = 1;
    canvas.height = 1;
    if (!blob || blob.size === 0) throw new Error("编码失败");
    if (blob.size >= file.size) {
      return { file, width: source.width, height: source.height, sizeRatio: 1, compressed: false };
    }
    const output = new File([blob], outputFilename(file.name, plan.type), {
      type: plan.type,
      lastModified: Date.now()
    });
    return {
      file: output,
      width: size.width,
      height: size.height,
      sizeRatio: blob.size / file.size,
      compressed: true
    };
  } catch {
    return { file, width: 0, height: 0, sizeRatio: 1, compressed: false };
  }
}

/** 批量压缩并给出汇总，用于上传前的一次性提示 */
export async function compressImages(files: File[], options: CompressOptions = {}): Promise<CompressResult[]> {
  const results: CompressResult[] = [];
  for (const file of files) {
    results.push(await compressImage(file, options));
  }
  return results;
}

/** 汇总成一句提示；没有任何一张被压缩时返回空串 */
export function summarizeCompression(results: CompressResult[]): string {
  const compressed = results.filter(r => r.compressed);
  if (compressed.length === 0) return "";
  const before = compressed.reduce((sum, r) => {
    const original = r.file;
    return sum + original.size / r.sizeRatio;
  }, 0);
  const after = compressed.reduce((sum, r) => sum + r.file.size, 0);
  const saved = before > 0 ? Math.round((1 - after / before) * 100) : 0;
  return `已压缩 ${compressed.length} 张图片，体积减少约 ${saved}%`;
}
