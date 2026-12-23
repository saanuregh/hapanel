{
  lib,
  stdenv,
  buildGoModule,
  addDriverRunpath,
  alsa-lib,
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
  runpath = lib.makeLibraryPath (
    lib.optional isEGL addDriverRunpath.driverLink
    ++ [ alsa-lib ]
    ++ lib.optionals isEGL [
      libGL
      libgbm
      libinput
    ]
  );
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

  vendorHash = "sha256-UtFyrmeip1gRUyX6Aehx4rqNz/lxsxeB8EL/Xhqp6XM=";

  env.CGO_ENABLED = "0";
  tags = [
    "mygo_nowebview"
    "mygo_noinspector"
  ]
  ++ lib.optionals isStatic [ "mygo_drm" ];

  ldflags = [
    "-s"
    "-w"
    # Nixpkgs' Go defaults GO_EXTLINK_ENABLED=1, which forces external linking for
    # cross-builds (breaking purego without runtime/cgo and pulling libc into static builds).
    "-linkmode=internal"
  ]
  # The linker writes these, not patchelf: on aarch64 patchelf moves the first segment down to
  # address 0, which the kernel does not map for an unprivileged process, so it dies in exec.
  ++ lib.optionals (!isStatic) [
    "-I ${stdenv.cc.bintools.dynamicLinker}"
    "-r ${runpath}"
  ];
  # Its RPATH shrinking would drop the libraries that are only opened at run time.
  dontPatchELF = !isStatic;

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

  meta = {
    description = "Native full-screen Home Assistant wall panel kiosk for Linux (Go + MyGo, ${mode})";
    homepage = "https://github.com/saanuregh/hapanel";
    license = lib.licenses.mit;
    mainProgram = "hapanel";
    platforms = lib.platforms.linux;
  };
}
