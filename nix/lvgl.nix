{
  lib,
  stdenv,
  fetchFromGitHub,
  cmake,
  ninja,
  pkg-config,
  freetype,
  SDL2,
  libdrm,
  libinput,
  udev,
  libgbm,
  libGL,
  mode ? "headless", # "headless" | "desktop" | "kiosk" | "kiosk-egl"
}:
let
  isDesktop = mode == "desktop";
  isKiosk = mode == "kiosk" || mode == "kiosk-egl";
  isEGL = mode == "kiosk-egl";
  confFile = builtins.toFile "lv_conf.h" (
    ''
      #define HAPANEL_USE_SDL ${if isDesktop then "1" else "0"}
      #define HAPANEL_USE_DRM ${if isKiosk then "1" else "0"}
      #define HAPANEL_USE_DRM_EGL ${if isEGL then "1" else "0"}
    ''
    + builtins.readFile ../internal/ui/lv_conf.h
  );
  extraLibs = [
    "-lfreetype"
    "-lstdc++"
    "-lm"
    "-lpthread"
  ]
  ++ lib.optionals isDesktop [ "-lSDL2" ]
  ++ lib.optionals isKiosk [
    "-ldrm"
    "-linput"
    "-ludev"
  ]
  ++ lib.optionals isEGL [
    "-lgbm"
    "-ldl"
  ];
in
stdenv.mkDerivation rec {
  pname = "lvgl-${mode}";
  version = "9.6.0";

  src = fetchFromGitHub {
    owner = "lvgl";
    repo = "lvgl";
    rev = "v${version}";
    hash = "sha256-CF+Vd0f+oONispeiPZpnnLwlBm/EQsJWa177SgNB9Oo=";
  };

  # Serialize ThorVG SwCanvas lifecycle across LVGL swdraw pthread workers; upstream ThorVG
  # mutates non-atomic rendererCnt and static ImageLoader::cs inside tvg_swcanvas_create/destroy.
  patches = [ ./lvgl-thorvg-serialize.patch ];

  nativeBuildInputs = [
    cmake
    ninja
    pkg-config
  ];

  propagatedBuildInputs = [
    freetype
  ]
  ++ lib.optionals isDesktop [ SDL2 ]
  ++ lib.optionals isKiosk [
    libdrm
    libinput
    udev
  ]
  ++ lib.optionals isEGL [
    libgbm
    libGL
  ];

  NIX_CFLAGS_COMPILE = lib.optionalString isKiosk "-I${libdrm.dev}/include/libdrm";

  cmakeFlags = [
    "-DLV_BUILD_CONF_PATH=${confFile}"
    "-DCONFIG_LV_BUILD_EXAMPLES=OFF"
    "-DCONFIG_LV_BUILD_DEMOS=OFF"
    "-DCONFIG_LV_USE_THORVG=ON"
    "-DCONFIG_LV_USE_THORVG_INTERNAL=ON"
    "-DLV_BUILD_INSTALL=ON"
  ];

  # Static liblvgl.a + liblvgl_thorvg.a have a cyclic reference and need C++ runtime + drivers;
  # list them directly in Libs: so `#cgo pkg-config: lvgl` links cleanly without --static hacks.
  postInstall = ''
    cat > $out/lib/pkgconfig/lvgl.pc <<EOF
    prefix=$out
    includedir=\''${prefix}/include
    libdir=\''${prefix}/lib

    Name: lvgl
    Description: Light and Versatile Graphics Library (${mode})
    Version: ${version}
    Cflags: -I\''${includedir} -I\''${includedir}/lvgl -DLV_CONF_INCLUDE_SIMPLE
    Libs: -L\''${libdir} -Wl,--start-group -llvgl -llvgl_thorvg -Wl,--end-group ${lib.concatStringsSep " " extraLibs}
    EOF
  '';

  meta = {
    description = "LVGL v${version} static library built for hapanel (${mode})";
    license = lib.licenses.mit;
    platforms = lib.platforms.linux;
  };
}
