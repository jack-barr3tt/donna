export const scratchpadIdleMs = 4000;

const storageKey = "donna.scratchpad";

export type ParagraphRange = {
  start: number;
  end: number;
  text: string;
};

export type TrackedParagraph = {
  id: string;
  text: string;
  editedAt: number;
};

export type ScratchpadSnapshot = {
  text: string;
  paragraphs: TrackedParagraph[];
  error: string;
};

type StoredParagraph = {
  text: string;
  editedAt: number;
};

const listeners = new Set<() => void>();
let editor: HTMLTextAreaElement | null = null;
let snapshot: ScratchpadSnapshot = readSnapshot();

function readSnapshot(): ScratchpadSnapshot {
  const stored = readStorage();
  return {
    text: stored.text,
    paragraphs: syncParagraphs(
      stored.paragraphs.map((paragraph) => ({
        id: crypto.randomUUID(),
        text: paragraph.text,
        editedAt: paragraph.editedAt,
      })),
      stored.text,
      Date.now(),
    ),
    error: "",
  };
}

function readStorage(): { text: string; paragraphs: StoredParagraph[] } {
  try {
    const raw = localStorage.getItem(storageKey);
    if (!raw) {
      return { text: "", paragraphs: [] };
    }
    try {
      const parsed = JSON.parse(raw) as { text?: unknown; paragraphs?: unknown };
      if (parsed && typeof parsed.text === "string") {
        const paragraphs = Array.isArray(parsed.paragraphs)
          ? parsed.paragraphs.flatMap((item) => {
              if (
                item &&
                typeof item === "object" &&
                "text" in item &&
                "editedAt" in item &&
                typeof item.text === "string" &&
                typeof item.editedAt === "number"
              ) {
                return [{ text: item.text, editedAt: item.editedAt }];
              }
              return [];
            })
          : [];
        return { text: parsed.text, paragraphs };
      }
    } catch {
      return { text: raw, paragraphs: [] };
    }
    return { text: raw, paragraphs: [] };
  } catch {
    return { text: "", paragraphs: [] };
  }
}

function writeStorage(next: ScratchpadSnapshot): void {
  try {
    if (!next.text) {
      localStorage.removeItem(storageKey);
      return;
    }
    localStorage.setItem(
      storageKey,
      JSON.stringify({
        text: next.text,
        paragraphs: next.paragraphs.map(({ text, editedAt }) => ({ text, editedAt })),
      }),
    );
  } catch {
    // Private mode and quota errors leave the in-memory note in place.
  }
}

function emit(next: ScratchpadSnapshot): void {
  snapshot = next;
  writeStorage(next);
  for (const listener of listeners) {
    listener();
  }
}

export function subscribeScratchpad(listener: () => void): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

export function getScratchpadSnapshot(): ScratchpadSnapshot {
  return snapshot;
}

export function setScratchpadEditor(next: HTMLTextAreaElement | null): void {
  editor = next;
}

export function setScratchpadText(text: string): void {
  emit({
    text,
    paragraphs: syncParagraphs(snapshot.paragraphs, text, Date.now()),
    error: snapshot.error,
  });
}

export function setScratchpadError(error: string): void {
  emit({ ...snapshot, error });
}

export function scratchpadHeldIndexes(): Set<number> {
  if (!editor || document.activeElement !== editor) {
    return new Set();
  }
  return paragraphHeldByCursor(snapshot.text, editor.selectionStart, editor.selectionEnd);
}

export function markScratchpadParagraphSent(id: string, body: string): void {
  const range = paragraphRanges(snapshot.text).find((item) => item.text.trim() === body);
  const paragraphs = snapshot.paragraphs.filter((item) => item.id !== id);
  if (!range) {
    emit({ ...snapshot, paragraphs, error: "" });
    return;
  }
  const removed = removeParagraph(snapshot.text, range);
  if (editor) {
    const start = adjustCursor(editor.selectionStart, removed.removedStart, removed.removedEnd);
    const end = adjustCursor(editor.selectionEnd, removed.removedStart, removed.removedEnd);
    queueMicrotask(() => {
      editor?.focus();
      editor?.setSelectionRange(start, end);
    });
  }
  emit({
    text: removed.text,
    paragraphs: syncParagraphs(paragraphs, removed.text, Date.now()),
    error: "",
  });
}

export function markScratchpadParagraphFailed(id: string, error: string): void {
  emit({
    ...snapshot,
    paragraphs: snapshot.paragraphs.map((item) =>
      item.id === id ? { ...item, editedAt: Date.now() } : item,
    ),
    error,
  });
}

export function paragraphRanges(value: string): ParagraphRange[] {
  const ranges: ParagraphRange[] = [];
  const separator = /\n[ \t]*\n+/g;
  let cursor = 0;
  let match: RegExpExecArray | null;

  const consider = (start: number, end: number) => {
    const text = value.slice(start, end);
    if (text.trim()) {
      ranges.push({ start, end, text });
    }
  };

  while ((match = separator.exec(value))) {
    consider(cursor, match.index);
    cursor = match.index + match[0].length;
  }
  consider(cursor, value.length);
  return ranges;
}

export function syncParagraphs(
  previous: TrackedParagraph[],
  value: string,
  now: number,
): TrackedParagraph[] {
  const unused = [...previous];
  return paragraphRanges(value).map((range) => {
    const index = unused.findIndex((item) => item.text === range.text);
    if (index >= 0) {
      const [kept] = unused.splice(index, 1);
      return kept;
    }
    return { id: crypto.randomUUID(), text: range.text, editedAt: now };
  });
}

export function removeParagraph(
  value: string,
  range: ParagraphRange,
): { text: string; removedStart: number; removedEnd: number } {
  const ranges = paragraphRanges(value);
  const index = ranges.findIndex((item) => item.start === range.start && item.end === range.end);
  if (index < 0) {
    return { text: value, removedStart: 0, removedEnd: 0 };
  }
  if (ranges.length === 1) {
    return { text: "", removedStart: 0, removedEnd: value.length };
  }
  if (index < ranges.length - 1) {
    const removedStart = range.start;
    const removedEnd = ranges[index + 1].start;
    return {
      text: value.slice(0, removedStart) + value.slice(removedEnd),
      removedStart,
      removedEnd,
    };
  }
  const previous = ranges[index - 1];
  return {
    text: value.slice(0, previous.end) + value.slice(range.end),
    removedStart: previous.end,
    removedEnd: range.end,
  };
}

export function adjustCursor(cursor: number, removedStart: number, removedEnd: number): number {
  if (cursor <= removedStart) {
    return cursor;
  }
  if (cursor >= removedEnd) {
    return cursor - (removedEnd - removedStart);
  }
  return removedStart;
}

export function paragraphHeldByCursor(
  value: string,
  selectionStart: number,
  selectionEnd: number,
): Set<number> {
  const held = new Set<number>();
  const from = Math.min(selectionStart, selectionEnd);
  const to = Math.max(selectionStart, selectionEnd);
  paragraphRanges(value).forEach((range, index) => {
    if (from === to) {
      if (from >= range.start && from <= range.end) {
        held.add(index);
      }
      return;
    }
    if (from < range.end && to > range.start) {
      held.add(index);
    }
  });
  return held;
}
