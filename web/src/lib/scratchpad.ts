import { revokePendingImages, type PendingImage } from "./images";

export const scratchpadIdleMs = 4000;

const storageKey = "donna.scratchpad";
const autoSendStorageKey = "donna.scratchpad.autoSend";

export type ScratchpadSnapshot = {
  text: string;
  images: PendingImage[];
  editedAt: number;
  error: string;
  sending: boolean;
  autoSendOnLeave: boolean;
};

export function scratchpadHasContent(snapshot: ScratchpadSnapshot): boolean {
  return snapshot.text.trim() !== "" || snapshot.images.length > 0;
}

const listeners = new Set<() => void>();
let editor: HTMLTextAreaElement | null = null;
let snapshot: ScratchpadSnapshot = readSnapshot();

function readAutoSendOnLeave(): boolean {
  try {
    const stored = localStorage.getItem(autoSendStorageKey);
    if (stored === "off") {
      return false;
    }
  } catch {
    // Private mode leaves auto-send enabled.
  }
  return true;
}

function writeAutoSendOnLeave(enabled: boolean): void {
  try {
    if (enabled) {
      localStorage.removeItem(autoSendStorageKey);
      return;
    }
    localStorage.setItem(autoSendStorageKey, "off");
  } catch {
    // Private mode and quota errors leave the in-memory preference in place.
  }
}

function readSnapshot(): ScratchpadSnapshot {
  const stored = readStorage();
  return {
    text: stored.text,
    images: [],
    editedAt: stored.editedAt,
    error: "",
    sending: false,
    autoSendOnLeave: readAutoSendOnLeave(),
  };
}

function readStorage(): { text: string; editedAt: number } {
  try {
    const raw = localStorage.getItem(storageKey);
    if (!raw) {
      return { text: "", editedAt: 0 };
    }
    try {
      const parsed = JSON.parse(raw) as {
        text?: unknown;
        editedAt?: unknown;
        paragraphs?: unknown;
      };
      if (parsed && typeof parsed.text === "string") {
        if (typeof parsed.editedAt === "number") {
          return { text: parsed.text, editedAt: parsed.editedAt };
        }
        return { text: parsed.text, editedAt: latestParagraphEditedAt(parsed.paragraphs) };
      }
    } catch {
      return { text: raw, editedAt: Date.now() };
    }
    return { text: raw, editedAt: Date.now() };
  } catch {
    return { text: "", editedAt: 0 };
  }
}

function latestParagraphEditedAt(paragraphs: unknown): number {
  if (!Array.isArray(paragraphs)) {
    return Date.now();
  }
  let latest = 0;
  for (const item of paragraphs) {
    if (
      item &&
      typeof item === "object" &&
      "editedAt" in item &&
      typeof item.editedAt === "number" &&
      item.editedAt > latest
    ) {
      latest = item.editedAt;
    }
  }
  return latest || Date.now();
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
        editedAt: next.editedAt,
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
    ...snapshot,
    text,
    editedAt: Date.now(),
  });
}

export function addScratchpadImages(images: PendingImage[]): void {
  if (images.length === 0) {
    return;
  }
  emit({
    ...snapshot,
    images: [...snapshot.images, ...images],
    editedAt: Date.now(),
  });
}

export function removeScratchpadImage(id: string): void {
  const removed = snapshot.images.filter((image) => image.id === id);
  revokePendingImages(removed);
  emit({
    ...snapshot,
    images: snapshot.images.filter((image) => image.id !== id),
    editedAt: Date.now(),
  });
}

export function setScratchpadSending(sending: boolean): void {
  emit({ ...snapshot, sending });
}

export function setScratchpadAutoSendOnLeave(autoSendOnLeave: boolean): void {
  writeAutoSendOnLeave(autoSendOnLeave);
  emit({ ...snapshot, autoSendOnLeave });
}

export function scratchpadIsOpen(): boolean {
  return Boolean(editor && !document.hidden);
}

export function markScratchpadSent(body: string, imageIds: string[]): void {
  const sameText = snapshot.text.trim() === body;
  const sameImages =
    snapshot.images.length === imageIds.length &&
    snapshot.images.every((image, index) => image.id === imageIds[index]);
  if (!sameText || !sameImages) {
    emit({ ...snapshot, error: "", sending: false });
    return;
  }
  revokePendingImages(snapshot.images);
  emit({
    ...snapshot,
    text: "",
    images: [],
    editedAt: Date.now(),
    error: "",
    sending: false,
  });
}

export function markScratchpadFailed(error: string): void {
  emit({
    ...snapshot,
    editedAt: Date.now(),
    error,
    sending: false,
  });
}
