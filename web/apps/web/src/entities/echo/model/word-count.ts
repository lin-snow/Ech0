const CJK = /[぀-ヿ㐀-䶿一-鿿가-힯]/g;

/**
 * Count words the way a reader would: strip Markdown syntax and fenced code,
 * count CJK characters individually, and count the remaining runs as words.
 */
export function countWords(content: string): number {
  const stripped = content
    .replace(/```[\s\S]*?```/g, " ")
    .replace(/`[^`]*`/g, " ")
    .replace(/!\[[^\]]*\]\([^)]*\)/g, " ")
    .replace(/\[([^\]]*)\]\([^)]*\)/g, "$1")
    .replace(/[#>*_~`[\]()!-]+/g, " ")
    .trim();

  if (!stripped) return 0;

  const cjk = stripped.match(CJK)?.length ?? 0;
  const words = stripped.replace(CJK, " ").split(/\s+/).filter(Boolean).length;

  return cjk + words;
}
