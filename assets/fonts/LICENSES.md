# Bundled Font Licenses

`hapanel` embeds two open-source fonts so it builds offline and renders consistently on minimal
Linux kiosks without requiring system font packages.

## Inter (`Inter-*.ttf`, instanced from `InterVariable.ttf`)

- **Version**: 4.1
- **Upstream**: https://rsms.me/inter/
- **License**: SIL Open Font License 1.1 (OFL-1.1)
- **Copyright**: Copyright 2020 The Inter Project Authors (https://github.com/rsms/inter)

## Material Design Icons (`MaterialDesignIcons.ttf`)

- **Version**: 7.4.47
- **Upstream**: https://pictogrammers.com/library/mdi/
- **License**: Apache License 2.0 (Pictogrammers Free License)
- **Copyright**: Copyright (c) Pictogrammers / Austin Andrews and contributors

To regenerate `assets/icons.txt` from `assets/fonts/MaterialDesignIcons.ttf`, run:

```sh
python3 scripts/update-fonts.py
```
