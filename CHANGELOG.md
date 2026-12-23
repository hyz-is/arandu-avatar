# Changelog

Everything worth knowing about a release of Arandu Avatar is recorded here.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and
the versions follow [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

A published module version is immutable: Go serves it from the proxy forever, so
a release is corrected by another release and never by moving a tag.

## [Unreleased]

## [0.5.0] - 2026-12-23

### Added

- `Picture.PNG(side)` draws the drawing as a PNG of `side` pixels (`MinPNGSide` 16 to
  `MaxPNGSide` 1024, `ErrPNGSide` otherwise), for a screen that has no SVG, such as a native
  application. It reads the SVG `Picture.SVG` writes and draws that same picture again as pixels
  (flat colour, the sunset's two gradients, the letters of the initials in a bold Go font), so
  the two forms cannot disagree: there is no second drawing of any style. The same seed is the
  same PNG, byte for byte. A photo is not drawn here, `Open` serves it.
- Tests that draw every style and compare the PNG with the colours the SVG writes.

### Changed

- `golang.org/x/text` is now an indirect requirement, because the Go font is read by
  `golang.org/x/image/font/opentype`. It is pure Go and `x/image` remains the only direct
  third-party dependency.

## [0.4.0] - 2026-12-10

### Added

- The package `photo`: `photo.Fit` turns an uploaded photo that is not a square
  avatar -- a shop front, a dish, a room -- into a frame per side asked for, its
  proportions kept and never larger than it came, through the avatar's own
  pipeline: the type read from the bytes, the declared size held against
  `Limits.MaxPixels` before decoding, the EXIF orientation applied, and the photo
  encoded again, so no frame carries EXIF, GPS, a thumbnail or a comment.
  `photo.Bounds` is the size `Fit` gives, without decoding. The first application
  to use it is Guiaponto, whose business photos were served with the GPS of the
  phone that took them. It scales a photo while it is still stored the way the
  camera wrote it and turns only the scaled copy upright, so a phone's portrait
  photo is not walked pixel by pixel at full size. `Process`, the avatar's square,
  is unchanged.

## [0.3.2] - 2026-11-26

### Fixed

- The "Carinha" drawing (`beam`) wrote its smiling mouth as
  `M30 49Q40 56Q50 49`, which has two numbers where a quadratic curve needs four,
  so a browser drew no mouth for half of the seeds and wrote `<path> attribute d:
  Expected number` in the console of every page that listed the drawings (the
  editor shows all eleven). The path is now `M30 49Q40 56 50 49`. The drawing a
  seed gets is the same as before; only its mouth is now there.

### Added

- A test that reads the `d` of every path of every drawing, across 300 seeds each,
  and refuses what a browser refuses (a command with the wrong count of numbers),
  and one that pins the shape of the Carinha's mouth.

## [0.3.1] - 2026-11-24

### Changed

- The script and the stylesheet are served as `avatar.js` and `avatar.css`
  (`ScriptAsset`, `StylesheetAsset`), where they were `arandu-avatar.js` and
  `arandu-avatar.css`: the address of a file a page loads is on the application's
  own domain, and an application that does not show the Arandu name in its pages
  could not use the package. `avatar.Assets()` writes the new addresses; only an
  application that wrote the old names by hand has to change them.

## [0.3.0] - 2026-11-24

### Added

- `AvatarService.Erase` and `TeamService.Erase`: forget everything kept for an
  owner -- the photo and the Gravatar copy with their files, the choice of
  drawing and the row -- for an account that is closed or deleted. The team's
  needs `avatar.manage_all`. The act is the new event `avatar.erased`.
- `Config.Audience`: who may look at another person's picture and editor through
  the routes. Nil keeps what it was: anybody signed in to the space.
- `Config.StaleVersion`: `StaleNotFound` answers 404 to a replaced address instead
  of redirecting to the current one. The default stays `StaleRedirect`.

## [0.2.1] - 2026-11-15

### Changed

- Requires Hesape v0.109.0, Framework v0.71.0 and Kyse v0.53.1.

## [0.2.0] - 2026-11-15

### Changed

- The editor draws `ypy-*` attributes and a change is recognised by the
  `YPY-Request` header, so the Framework is required at `>= 0.71`.

## [0.1.0] - 2026-11-13

### Added

- The avatar of the people of a multi-tenant application and the logo of its
  companies' spaces. An avatar is drawn from the first source of
  `Config.Chain` that has something to show -- the photo the person sent, their
  Gravatar when they switched it on, and a drawing made from their name, which
  cannot fail -- and is one row per owner and space in the `avatars` table
  (migration `20261113_0001_create_avatars`; run `aru migrate`).
- Photos: up to 5 MB, JPEG, PNG or WebP by their bytes, never by name or
  announced type; the declared size is held against `Config.MaxPixels` before a
  pixel is decoded; the EXIF orientation is applied; the square a person framed
  is cut (fractions, clamped into the picture) and scaled with a Catmull-Rom
  filter to `Config.Sizes` (64, 128 and 256 pixels by default); the variants are
  encoded again -- JPEG, or PNG when the picture is transparent -- which removes
  EXIF and GPS. They are kept on `Config.Files` under keys the server generates.
  Pure Go: the standard library and `golang.org/x/image`; no cgo.
- Serving: `GET /avatars/{users,organizations}/{id}/{version}/{size}` with an
  entity tag, `304`, `Cache-Control: private, max-age=31536000, immutable`
  (`public` with `Config.PublicCache`, for a CDN in front), a short-lived redirect
  from a replaced version to the current one, and `nosniff`. A photo is never
  served by a public address of the bucket.
- Gravatar: only when the person switches it on. One request by the server,
  with the SHA-256 of the e-mail, `d=404` and `r=g`; the copy is kept here and
  served from here, and a changed e-mail stops showing it. Switch on, refresh and
  switch off. Declared in `arandu.mod.toml` as `network = true`.
- Eleven generated styles, deterministic SVG made from the owner's identifier:
  `initials`, `identicon`, `pattern`, `beam`, `marble`, `pixel`, `ring`, `sunset`,
  `bauhaus`, `shapes` and `silhouette`, coloured by `Config.Palette`.
- Owners: a person (`avatar.User`) and an organization (`avatar.Organization`).
  The application names them with `Config.Directory`.
- The policy: `AvatarPolicy` and `TeamPolicy`, with the actions `AvatarView`,
  `AvatarUpdate`, `AvatarManageOrganization`, `AvatarViewAll` and
  `AvatarManageAll`. A person changes their own avatar; whoever holds
  `AvatarManageOrganization` changes the logo of an organization; the platform
  team, a subject of `Config.TeamTenant`, views and changes any. `Actions()` and
  `TeamActions()` are what to declare in the `arandu-permission` catalogue.
- The activity log: every change and removal is recorded in the log `avatar`, in
  the tenant of the Grant, by the subject who acted.
- The bridge: `Module.Resolve` (one query for any number of owners), `Picture`,
  `URL` and `Editor`, and `Picture.SVG`, `DataURI`, `URL`, `Srcset`, `Initials`.
- Two Kyse components in `components`: `AvatarImage` (sizes `xs` to `2xl`, the
  drawing under the photo, `srcset`, `loading`, the name read aloud, no layout
  shift) and `AvatarEditor` (in place or in a dialog: drop or choose a photo, a
  frame to drag, zoom and move with the keyboard, three previews, Gravatar, a grid
  of styles, remove), with `components.Render` for `Config.Render`. No inline
  script or style: the behaviours `avatar-image` and `avatar-editor` are served as
  `arandu-avatar.js`, and `arandu-avatar.css` as the stylesheet; `avatar.Assets()`
  writes both tags.
- Translations in `pt-BR` and `en`, under the group `avatar`.

