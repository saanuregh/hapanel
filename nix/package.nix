{
  lib,
  buildGoModule,
  addDriverRunpath,
  libGL,
  libgbm,
  libinput,
  mode ? "kiosk", # "kiosk" (static -tags mygo_drm) | "kiosk-egl" (dynamic purego GPU+DRM) | "desktop"
}:
let
  isStatic = mode == "kiosk";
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

  vendorHash = "sha256-3l3GQGMrkG24CDRCaAN7W7duEc+Y7nGLPLgFB+VtFJY=";

  env.CGO_ENABLED = "0";
  tags = lib.optionals isStatic [ "mygo_drm" ];

  nativeBuildInputs = lib.optionals isEGL [ addDriverRunpath ];

  ldflags = [
    "-s"
    "-w"
  ];

  subPackages = [
    "cmd/hapanel"
    "cmd/screenshot"
  ];

  doCheck = true;
  checkPhase = ''
    runHook preCheck
    go test ./...
    runHook postCheck
  '';

  postFixup = lib.optionalString isEGL ''
    addDriverRunpath $out/bin/hapanel
    patchelf --add-rpath ${
      lib.makeLibraryPath [
        libGL
        libgbm
        libinput
      ]
    } $out/bin/hapanel
  '';

  meta = {
    description = "Native full-screen Home Assistant wall panel kiosk for Linux (Go + MyGo, ${mode})";
    homepage = "https://github.com/saanuregh/hapanel";
    license = lib.licenses.mit;
    mainProgram = "hapanel";
    platforms = lib.platforms.linux;
  };
}
