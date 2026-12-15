{
  lib,
  buildGoModule,
  pkg-config,
  addDriverRunpath,
  alsa-lib,
  libGL,
  libgbm,
  lvgl,
  mode ? "kiosk", # "headless" | "desktop" | "kiosk" | "kiosk-egl"
}:
let
  isEGL = mode == "kiosk-egl";
  pname =
    if mode == "kiosk" then
      "hapanel"
    else if mode == "kiosk-egl" then
      "hapanel-egl"
    else
      "hapanel-${mode}";
in
buildGoModule {
  inherit pname;
  version = "0.1.0";

  src = lib.fileset.toSource {
    root = ./..;
    fileset = lib.fileset.unions [
      ../go.mod
      ../go.sum
      ../assets
      ../cmd
      ../internal
      ../tests/dashboards
    ];
  };

  vendorHash = "sha256-yNrBPC0ARQft2h6kcJFWtJKSwjea7sUHBLc+g6BKOHk=";

  nativeBuildInputs = [ pkg-config ] ++ lib.optionals isEGL [ addDriverRunpath ];
  buildInputs = [
    alsa-lib
    lvgl
  ];

  ldflags = [
    "-s"
    "-w"
  ];

  subPackages =
    if mode == "headless" then
      [
        "cmd/hapanel"
        "cmd/screenshot"
      ]
    else
      [ "cmd/hapanel" ];

  # Run the full Go + LVGL headless test suite on the headless check build;
  # skip Cgo tests on DRM/SDL kiosk builds where no display exists in the sandbox.
  doCheck = mode == "headless";
  checkPhase = lib.optionalString (mode == "headless") ''
    runHook preCheck
    go test -race ./...
    runHook postCheck
  '';

  # LVGL's EGL DRM driver loads libEGL.so.1 / libGLESv2.so.2 via dlopen at runtime.
  postFixup = lib.optionalString isEGL ''
    addDriverRunpath $out/bin/hapanel
    patchelf --add-rpath ${
      lib.makeLibraryPath [
        libGL
        libgbm
      ]
    } $out/bin/hapanel
  '';

  meta = {
    description = "Native full-screen Home Assistant wall panel kiosk for Linux (Go + LVGL, ${mode})";
    homepage = "https://github.com/saanuregh/hapanel";
    license = lib.licenses.mit;
    mainProgram = "hapanel";
    platforms = lib.platforms.linux;
  };
}
