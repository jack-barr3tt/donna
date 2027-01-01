import { putAttachment, type CreateAttachment } from "../api/generated";

export const imageAccept = "image/jpeg,image/png,image/heic,image/heif,.jpg,.jpeg,.png,.heic,.heif";

export type PendingImage = {
  id: string;
  file: File;
  previewUrl: string;
  contentType: string;
};

const jpegTypes = new Set(["image/jpeg", "image/jpg", "image/pjpeg"]);
const pngTypes = new Set(["image/png"]);
const heicTypes = new Set(["image/heic", "image/heif", "image/heic-sequence", "image/heif-sequence"]);

export function imageContentType(file: File): string | null {
  const type = file.type.trim().toLowerCase();
  if (jpegTypes.has(type)) {
    return "image/jpeg";
  }
  if (pngTypes.has(type)) {
    return "image/png";
  }
  if (heicTypes.has(type)) {
    return "image/heic";
  }

  const name = file.name.trim().toLowerCase();
  if (name.endsWith(".jpg") || name.endsWith(".jpeg")) {
    return "image/jpeg";
  }
  if (name.endsWith(".png")) {
    return "image/png";
  }
  if (name.endsWith(".heic") || name.endsWith(".heif")) {
    return "image/heic";
  }

  return null;
}

export function pendingImagesFromFiles(files: Iterable<File>): PendingImage[] {
  const next: PendingImage[] = [];
  for (const file of files) {
    const contentType = imageContentType(file);
    if (!contentType) {
      continue;
    }
    next.push({
      id: crypto.randomUUID(),
      file,
      previewUrl: URL.createObjectURL(file),
      contentType,
    });
  }
  return next;
}

export function revokePendingImages(images: PendingImage[]): void {
  for (const image of images) {
    URL.revokeObjectURL(image.previewUrl);
  }
}

export function createAttachments(images: PendingImage[]): CreateAttachment[] {
  return images.map((image) => ({
    id: image.id,
    kind: "image",
    content_type: image.contentType,
  }));
}

export async function uploadThreadImages(threadId: string, images: PendingImage[]): Promise<void> {
  for (const image of images) {
    await putAttachment(image.id, image.file, {
      headers: {
        "Content-Type": image.contentType,
        "X-Thread-Id": threadId,
      },
    });
  }
}

export function clipboardImageFiles(data: DataTransfer | null): File[] {
  if (!data) {
    return [];
  }
  const files: File[] = [];
  for (const item of data.items) {
    if (item.kind !== "file") {
      continue;
    }
    const file = item.getAsFile();
    if (file && imageContentType(file)) {
      files.push(file);
    }
  }
  if (files.length > 0) {
    return files;
  }
  return [...data.files].filter((file) => imageContentType(file));
}
