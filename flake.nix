{
  description = "hapanel — native full-screen Home Assistant wall panel kiosk for Linux";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";
  };

  outputs =
    { self, nixpkgs }:
    let
      systems = [
        "x86_64-linux"
        "aarch64-linux"
      ];
      forAllSystems = nixpkgs.lib.genAttrs systems;
      overlay = final: _prev: {
        hapanel = final.callPackage ./nix/package.nix { };
        hapanel-desktop = final.callPackage ./nix/package.nix { desktop = true; };
      };
      pkgsFor =
        system:
        import nixpkgs {
          inherit system;
          overlays = [ overlay ];
        };
      nixosModule = import ./nix/module.nix { inherit self; };
    in
    {
      overlays.default = overlay;

      nixosModules = {
        hapanel = nixosModule;
        default = nixosModule;
      };

      packages = forAllSystems (
        system:
        let
          pkgs = pkgsFor system;
          lvglHeadless = pkgs.callPackage ./nix/lvgl.nix { mode = "headless"; };
          lvglDesktop = pkgs.callPackage ./nix/lvgl.nix { mode = "desktop"; };
          lvglKiosk = pkgs.callPackage ./nix/lvgl.nix { mode = "kiosk"; };
          lvglKioskEGL = pkgs.callPackage ./nix/lvgl.nix { mode = "kiosk-egl"; };
          headlessGo = pkgs.callPackage ./nix/go-package.nix {
            lvgl = lvglHeadless;
            mode = "headless";
          };
          desktopGo = pkgs.callPackage ./nix/go-package.nix {
            lvgl = lvglDesktop;
            mode = "desktop";
          };
          hapanelGo = pkgs.callPackage ./nix/go-package.nix {
            lvgl = lvglKiosk;
            mode = "kiosk";
          };
          hapanelGoEGL = pkgs.callPackage ./nix/go-package.nix {
            lvgl = lvglKioskEGL;
            mode = "kiosk-egl";
          };
          debArch = if system == "aarch64-linux" then "arm64" else "amd64";
          debGo = pkgs.runCommand "hapanel-deb-${debArch}" { nativeBuildInputs = [ pkgs.nfpm ]; } ''
            mkdir -p work/contrib
            cp ${hapanelGo}/bin/hapanel work/hapanel
            cp ${./contrib/hapanel.service} work/contrib/hapanel.service
            cp ${./contrib/99-hapanel-backlight.rules} work/contrib/99-hapanel-backlight.rules
            cp ${./contrib/config.toml.example} work/contrib/config.toml.example
            cp ${./nfpm.yaml} work/nfpm.yaml
            cd work
            ARCH=${debArch} nfpm package --packager deb --target $out
          '';
        in
        {
          default = pkgs.hapanel;
          hapanel = pkgs.hapanel;
          desktop = pkgs.hapanel-desktop;
          lvgl-headless = lvglHeadless;
          lvgl-desktop = lvglDesktop;
          lvgl-kiosk = lvglKiosk;
          lvgl-kiosk-egl = lvglKioskEGL;
          headless-go = headlessGo;
          desktop-go = desktopGo;
          hapanel-go = hapanelGo;
          hapanel-go-egl = hapanelGoEGL;
          deb-go = debGo;
        }
      );

      formatter = forAllSystems (system: import ./nix/formatter.nix (pkgsFor system));

      devShells = forAllSystems (
        system:
        let
          pkgs = pkgsFor system;
          desktopLibs = [
            pkgs.libGL
            pkgs.libxkbcommon
            pkgs.wayland
            pkgs.libx11
            pkgs.libxcursor
            pkgs.libxi
            pkgs.libxrandr
          ];
        in
        {
          default = pkgs.mkShell {
            inputsFrom = [
              pkgs.hapanel
              pkgs.hapanel-desktop
            ];
            packages = [
              pkgs.clippy
              pkgs.rust-analyzer
              pkgs.rustfmt
              pkgs.nixfmt
              pkgs.slint-lsp
              (pkgs.python3.withPackages (p: [ p.fonttools ]))
            ];
            LD_LIBRARY_PATH = pkgs.lib.makeLibraryPath desktopLibs;
          };

          go = pkgs.mkShell {
            packages = [
              pkgs.go
              pkgs.pkg-config
              pkgs.cmake
              pkgs.ninja
              pkgs.nfpm
              pkgs.clang-tools
              pkgs.nixfmt
              self.packages.${system}.lvgl-headless
            ];
          };
        }
      );

      checks = forAllSystems (
        system:
        let
          pkgs = pkgsFor system;
          formatter = import ./nix/formatter.nix pkgs;
          evalModule =
            extra:
            (nixpkgs.lib.nixosSystem {
              inherit system;
              modules = [
                nixosModule
                {
                  boot.loader.grub.device = "nodev";
                  fileSystems."/" = {
                    device = "/dev/null";
                    fsType = "ext4";
                  };
                  system.stateVersion = "25.05";
                  services.hapanel = {
                    enable = true;
                    url = "https://ha.example.com";
                    tokenFile = "/var/lib/hapanel/ha-token";
                  }
                  // extra;
                }
              ];
            }).config;
          explicitCfg = evalModule {
            backlight = {
              enable = true;
              device = "/sys/class/backlight/backlight";
              dayPercent = 10;
              nightPercent = 4;
            };
          };
          autoCfg = evalModule {
            backlight = {
              enable = true;
              device = "auto";
            };
          };
          explicitSvc = explicitCfg.systemd.services.hapanel;
          autoSvc = autoCfg.systemd.services.hapanel;
          refuses = extra: !(builtins.tryEval (evalModule extra).system.build.toplevel.drvPath).success;
          expectations = {
            "token loaded via LoadCredential only" =
              explicitSvc.serviceConfig.LoadCredential == "ha-token:/var/lib/hapanel/ha-token"
              && !(explicitSvc.environment ? HAPANEL_TOKEN_FILE);
            "getty@tty1 disabled by default" =
              !explicitCfg.systemd.services."getty@tty1".enable
              && !explicitCfg.systemd.services."autovt@tty1".enable;
            "explicit backlight keeps ProtectKernelTunables and grants single file rw" =
              explicitSvc.serviceConfig.ProtectKernelTunables
              && explicitSvc.serviceConfig.ReadWritePaths == [ "/sys/class/backlight/backlight/brightness" ];
            "auto backlight allows /sys/devices rw" =
              !autoSvc.serviceConfig.ProtectKernelTunables
              && autoSvc.serviceConfig.ReadWritePaths == [ "/sys/devices" ];
            "backlight enables udev rule" =
              nixpkgs.lib.hasInfix "SUBSYSTEM==\"backlight\"" explicitCfg.services.udev.extraRules;
            "refuses /nix/store tokenFile" = refuses { tokenFile = "/nix/store/fake-token"; };
            "refuses nightPercent > dayPercent" = refuses {
              backlight = {
                enable = true;
                dayPercent = 10;
                nightPercent = 20;
              };
            };
          };
          failures = nixpkgs.lib.attrNames (nixpkgs.lib.filterAttrs (_: ok: !ok) expectations);
        in
        {
          hapanel = pkgs.hapanel;
          desktop = pkgs.hapanel-desktop;
          fmt = pkgs.runCommand "hapanel-fmt" { } ''
            export RUFF_CACHE_DIR="$TMPDIR/ruff-cache"
            cp -r ${self} "$TMPDIR/src"
            chmod -R u+w "$TMPDIR/src"
            cd "$TMPDIR/src"
            ${nixpkgs.lib.getExe formatter} --no-cache --fail-on-change
            touch $out
          '';
          nixos-module = pkgs.runCommand "hapanel-nixos-module" { } ''
            ${nixpkgs.lib.concatMapStrings (f: "echo ${nixpkgs.lib.escapeShellArg "FAIL: ${f}"}\n") failures}
            ${if failures == [ ] then "touch $out" else "exit 1"}
          '';
        }
      );
    };
}
