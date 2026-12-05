import { test } from "node:test";
import assert from "node:assert/strict";
import {
  fitWithin,
  outputFilename,
  pickOutputType,
  summarizeCompression
} from "../src/utils/imageCompress.ts";

test("fitWithin: 最长边超过上限时等比缩小", () => {
  assert.deepEqual(fitWithin(4000, 3000, 1920), { width: 1920, height: 1440 });
  assert.deepEqual(fitWithin(3000, 4000, 1920), { width: 1440, height: 1920 });
});

test("fitWithin: 本来就不超过上限时尺寸不变", () => {
  assert.deepEqual(fitWithin(800, 600, 1920), { width: 800, height: 600 });
  assert.deepEqual(fitWithin(1920, 1080, 1920), { width: 1920, height: 1080 });
});

test("fitWithin: 极端细长图与非法入参不会缩成 0", () => {
  const r = fitWithin(10000, 2, 1920);
  assert.equal(r.width, 1920);
  assert.equal(r.height, 1);
  assert.deepEqual(fitWithin(100, 50, 0), { width: 100, height: 50 });
  assert.deepEqual(fitWithin(0, 0, 1920), { width: 0, height: 0 });
});

test("pickOutputType: JPEG/BMP 转 WebP，大 PNG 用更高质量", () => {
  const jpeg = { type: "image/jpeg", size: 3 * 1024 * 1024 };
  assert.deepEqual(pickOutputType(jpeg, true), { type: "image/webp", quality: 0.85 });
  assert.deepEqual(pickOutputType({ type: "image/bmp", size: 1024 }, true), { type: "image/webp", quality: 0.85 });
  const bigPng = { type: "image/png", size: 2 * 1024 * 1024 };
  assert.deepEqual(pickOutputType(bigPng, true), { type: "image/webp", quality: 0.92 });
});

test("pickOutputType: GIF、WebP、小 PNG、未知类型原样上传", () => {
  for (const file of [
    { type: "image/gif", size: 9 * 1024 * 1024 },
    { type: "image/webp", size: 9 * 1024 * 1024 },
    { type: "image/png", size: 100 * 1024 },
    { type: "image/svg+xml", size: 100 * 1024 },
    { type: "", size: 100 }
  ]) {
    assert.deepEqual(pickOutputType(file, true), { type: "skip" }, `${file.type} ${file.size}`);
  }
});

test("pickOutputType: 浏览器不能编码 WebP 时一律原样", () => {
  const jpeg = { type: "image/jpeg", size: 3 * 1024 * 1024 };
  assert.deepEqual(pickOutputType(jpeg, false), { type: "skip" });
});

test("outputFilename: 换扩展名并清理非法字符", () => {
  assert.equal(outputFilename("IMG_0001.JPG", "image/webp"), "IMG_0001.webp");
  assert.equal(outputFilename("截图: 最终版?.png", "image/webp"), "截图 最终版.webp");
  assert.equal(outputFilename("", "image/webp"), "image.webp");
  assert.equal(outputFilename("a.b.jpeg", "image/jpeg"), "a.b.jpg");
});

test("summarizeCompression: 只统计真正压缩过的图片", () => {
  const file = (name: string, size: number) => ({ name, size } as File);
  const text = summarizeCompression([
    { file: file("a.webp", 250), width: 1, height: 1, sizeRatio: 0.25, compressed: true },
    { file: file("b.png", 300), width: 0, height: 0, sizeRatio: 1, compressed: false }
  ]);
  assert.equal(text, "已压缩 1 张图片，体积减少约 75%");
  assert.equal(summarizeCompression([{ file: file("b.png", 300), width: 0, height: 0, sizeRatio: 1, compressed: false }]), "");
});
