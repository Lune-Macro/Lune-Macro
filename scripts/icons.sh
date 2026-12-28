#!/bin/sh
# Rebuild frontend/data/icons.js from the PNGs in frontend/icons/{items,mobs}
cd "$(dirname "$0")/../frontend"
ls_ids() { ls icons/$1 2>/dev/null | sed -n 's/\.png$//p' | sed 's/.*/"&"/' | paste -sd, -; }
printf '// Which item/mob icons are bundled in frontend/icons/. Regenerate with scripts/icons.sh after adding files.\nwindow.BSS_ICONS = { items: [%s], mobs: [%s] };\n' "$(ls_ids items)" "$(ls_ids mobs)" > data/icons.js
