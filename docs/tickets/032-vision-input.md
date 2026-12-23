# 032: Vision input

- **Phase:** 5, JavaScript, images, file arguments, approval rules and follow-ups
- **Status:** done
- **Depends on:** 006, 020
- **Spec:** §8.8, §9.1

## Goal

The agent can see a capture's images, with their time and place.

## Scope

- `backend/media/`: decode JPEG, HEIC and PNG, apply orientation, resize to `agent.image_max_edge_px`, encode as JPEG, and cache the result.
- Send images as `image_url` parts on every model call when vision is on. Otherwise the prompt says the image could not be seen.
- Image metadata (time, place name, locality) in the thread.
- Prompt guidance: describe what is shown, look it up rather than guess, and ask with up to three options when unsure.

## Out of scope

Capturing photos on iOS (045).

## Acceptance criteria

- [x] An iPhone HEIC fixture decodes with the correct orientation.
- [x] With vision off, an image capture is still handled and the prompt says the image was not seen.
- [x] The gift-idea photo leads to a suitable plan or question (manual check, or pending).

## Notes

- HEIC is decoded in pure Go with `github.com/gen2brain/h265` (MIT), so the production image stays `CGO_ENABLED=0`. Container transforms (`irot`/`imir`/`clap`) are applied first; EXIF orientation is applied when those transforms did not already rotate the pixels. The fixture is `backend/media/testdata/iphone.heic` (Apple / iPhone EXIF, orientation 6).
- Core loads image attachments onto the thread. When Settings vision is on, it attaches resized JPEGs from an in-memory cache keyed by content hash and `agent.image_max_edge_px`. The agent sends those JPEGs as `image_url` parts. When vision is off, the thread still lists time, place name and locality, and says the image could not be seen.
- Manual check on 23 Dec 2026: a photo capture of a blue mug with body "good christmas gift idea for priya", vision on, chat model `gpt-6.1-terra`, finished as a plan whose summary said the photo shows a blue mug and proposed `memory.memory_create` to save it as a Christmas gift idea for Priya.
