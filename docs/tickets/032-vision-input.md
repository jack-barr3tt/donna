# 032: Vision input

- **Phase:** 5, JavaScript, images, file arguments, approval rules and follow-ups
- **Status:** todo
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

- [ ] An iPhone HEIC fixture decodes with the correct orientation.
- [ ] With vision off, an image capture is still handled and the prompt says the image was not seen.
- [ ] The gift-idea photo leads to a suitable plan or question (manual check, or pending).

## Notes

- HEIC decoding may need cgo (libheif). If that complicates the build, convert on the device before upload and update §8.8 and 045.
