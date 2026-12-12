{
  lib,
  rustPlatform,
  stdenv,
  pkg-config,
  clippy,
  dejavu_fonts,
  fontconfig,
  freetype,
  libGL,
  libdrm,
  libgbm,
  libinput,
  libxkbcommon,
  makeFontsConf,
  udev,
  wayland,
  libx11,
  libxcursor,
  libxi,
  libxrandr,
  desktop ? false,
}:
let
  runtimeLibs =
    if desktop then
      [
        libGL
        libxkbcommon
        wayland
        libx11
        libxcursor
        libxi
        libxrandr
      ]
    else
      [ libGL ];
in
rustPlatform.buildRustPackage {
  pname = if desktop then "hapanel-desktop" else "hapanel";
  version = "0.1.0";

  src = lib.fileset.toSource {
    root = ./..;
    fileset = lib.fileset.unions [
      ../Cargo.toml
      ../Cargo.lock
      ../build.rs
      ../slint-project.json
      ../assets
      ../examples
      ../src
      ../tests
      ../ui
    ];
  };

  cargoLock.lockFile = ../Cargo.lock;

  buildNoDefaultFeatures = desktop;
  buildFeatures = lib.optionals desktop [ "desktop" ];

  nativeBuildInputs = [ pkg-config ];
  buildInputs = [
    fontconfig
    freetype
    libxkbcommon
  ]
  ++ lib.optionals (!desktop) [
    libdrm
    libgbm
    libinput
    udev
  ]
  ++ lib.optionals desktop [
    wayland
    libx11
    libxcursor
    libxi
    libxrandr
  ];

  # Run tests and clippy on native builds; skip under cross-compilation so test-only Slint
  # debug info stays out of cross-compiled kiosk binaries.
  doCheck = stdenv.buildPlatform.canExecute stdenv.hostPlatform;

  preCheck = ''
    export SLINT_EMIT_DEBUG_INFO=1
    export HOME=$TMPDIR
    export XDG_CACHE_HOME=$TMPDIR/cache
    mkdir -p $XDG_CACHE_HOME
    export FONTCONFIG_FILE=${makeFontsConf { fontDirectories = [ dejavu_fonts ]; }}
  '';

  nativeCheckInputs = [ clippy ];

  postCheck =
    if desktop then
      ''
        cargo clippy --offline --no-default-features --features desktop --all-targets -- -D warnings
      ''
    else
      ''
        cargo clippy --offline --all-targets -- -D warnings
      '';

  # glutin/winit load EGL and display libraries dynamically at runtime.
  postFixup = ''
    patchelf --add-rpath ${lib.makeLibraryPath runtimeLibs} $out/bin/hapanel
  '';

  meta = {
    description =
      if desktop then
        "Native Home Assistant wall panel (windowed desktop preview)"
      else
        "Native full-screen Home Assistant wall panel kiosk for Linux (DRM/KMS + Slint)";
    homepage = "https://github.com/saanuregh/hapanel";
    license = lib.licenses.mit;
    mainProgram = "hapanel";
    platforms = lib.platforms.linux;
  };
}
