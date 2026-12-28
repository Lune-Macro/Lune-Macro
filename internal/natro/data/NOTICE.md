# Natro Macro files

The files in `paths/`, `patterns/`, `img/` and the field defaults in `fielddefaults.json` come from
[Natro Macro](https://github.com/NatroTeam/NatroMacro), Copyright © Natro Team, and are used under the
GNU General Public License v3.0 (see the LICENSE file at the root of this repository).

- `paths/` and `patterns/` are Natro's AutoHotkey files, unchanged. Lune runs them with its own interpreter (`internal/ahk`).
- `img/` holds PNG copies of the reference images Natro embeds as base64 in `nm_image_assets/*/bitmaps.ahk`.
- `fielddefaults.json` is Natro's `FieldDefault` table from `submacros/natro_macro.ahk`, converted to JSON.

Upstream version: see `UPSTREAM.txt`.
