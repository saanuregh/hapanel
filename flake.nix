{
  description = "hapanel — native full-screen Home Assistant wall panel kiosk for Linux (Go + LVGL)";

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
        lvgl-headless = final.callPackage ./nix/lvgl.nix { mode = "headless"; };
        lvgl-desktop = final.callPackage ./nix/lvgl.nix { mode = "desktop"; };
        lvgl-kiosk = final.callPackage ./nix/lvgl.nix { mode = "kiosk"; };
        lvgl-kiosk-egl = final.callPackage ./nix/lvgl.nix { mode = "kiosk-egl"; };
        hapanel = final.callPackage ./nix/package.nix {
          lvgl = final.lvgl-kiosk;
          mode = "kiosk";
        };
        hapanel-egl = final.callPackage ./nix/package.nix {
          lvgl = final.lvgl-kiosk-egl;
          mode = "kiosk-egl";
        };
        hapanel-desktop = final.callPackage ./nix/package.nix {
          lvgl = final.lvgl-desktop;
          mode = "desktop";
        };
        hapanel-headless = final.callPackage ./nix/package.nix {
          lvgl = final.lvgl-headless;
          mode = "headless";
        };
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
          debArch = if system == "aarch64-linux" then "arm64" else "amd64";
          deb = pkgs.runCommand "hapanel-deb-${debArch}" { nativeBuildInputs = [ pkgs.nfpm ]; } ''
            mkdir -p work/contrib
            cp ${pkgs.hapanel}/bin/hapanel work/hapanel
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
          hapanel-egl = pkgs.hapanel-egl;
          desktop = pkgs.hapanel-desktop;
          headless = pkgs.hapanel-headless;
          inherit deb;
          lvgl-headless = pkgs.lvgl-headless;
          lvgl-desktop = pkgs.lvgl-desktop;
          lvgl-kiosk = pkgs.lvgl-kiosk;
          lvgl-kiosk-egl = pkgs.lvgl-kiosk-egl;
        }
      );

      formatter = forAllSystems (system: import ./nix/formatter.nix (pkgsFor system));

      devShells = forAllSystems (
        system:
        let
          pkgs = pkgsFor system;
        in
        {
          default = pkgs.mkShell {
            packages = [
              pkgs.go
              pkgs.pkg-config
              pkgs.cmake
              pkgs.ninja
              pkgs.nfpm
              pkgs.clang-tools
              pkgs.nixfmt
              pkgs.lvgl-headless
              (pkgs.python3.withPackages (p: [ p.fonttools ]))
            ];
          };
          desktop = pkgs.mkShell {
            packages = [
              pkgs.go
              pkgs.pkg-config
              pkgs.lvgl-desktop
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
            scaleFactor = 2.5;
            backlight = {
              enable = true;
              device = "/sys/class/backlight/backlight";
              dayPercent = 10;
              nightPercent = 4;
            };
          };
          autoCfg = evalModule {
            renderer = "egl";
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
            "software default uses hapanel without hardware.graphics and sets HAPANEL_SCALE_FACTOR" =
              explicitCfg.services.hapanel.renderer == "software"
              && explicitCfg.services.hapanel.package.pname == "hapanel"
              && !explicitCfg.hardware.graphics.enable
              && explicitSvc.environment.HAPANEL_SCALE_FACTOR == "2.5"
              && !(explicitSvc.environment ? SLINT_BACKEND)
              && !(explicitSvc.environment ? SLINT_SCALE_FACTOR);
            "egl renderer selects hapanel-egl and enables hardware.graphics" =
              autoCfg.services.hapanel.package.pname == "hapanel-egl" && autoCfg.hardware.graphics.enable;
            "refuses /nix/store tokenFile" = refuses { tokenFile = "/nix/store/fake-token"; };
            "refuses nightPercent > dayPercent" = refuses {
              backlight = {
                enable = true;
                dayPercent = 10;
                nightPercent = 20;
              };
            };
            "refuses removed femtovg renderer" = refuses { renderer = "femtovg"; };
          };
          failures = nixpkgs.lib.attrNames (nixpkgs.lib.filterAttrs (_: ok: !ok) expectations);
        in
        {
          hapanel = pkgs.hapanel;
          hapanel-egl = pkgs.hapanel-egl;
          desktop = pkgs.hapanel-desktop;
          headless = pkgs.hapanel-headless;
          deb = self.packages.${system}.deb;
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
