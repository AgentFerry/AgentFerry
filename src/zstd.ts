import { readFile } from "node:fs/promises";
import { zstdDecompressSync } from "node:zlib";
import { decompress as fzstdDecompress } from "fzstd";
import { statSafe } from "./util.js";

/**
 * dsh writes one zstd frame per append batch, concatenated in a single file.
 * Node's zstdDecompressSync only reads the first frame, so fzstd (which walks
 * every frame) is tried first.
 */
export function decompressZstd(data: Uint8Array): string {
  try {
    const out = fzstdDecompress(data);
    return Buffer.from(out).toString("utf8");
  } catch {
    try {
      return zstdDecompressSync(data).toString("utf8");
    } catch {
      return "";
    }
  }
}

export async function readZstdText(file: string, maxBytes = 256 * 1024 * 1024) {
  const st = await statSafe(file);
  if (!st || !st.isFile() || st.size > maxBytes) return null;
  try {
    return decompressZstd(new Uint8Array(await readFile(file)));
  } catch {
    return null;
  }
}
