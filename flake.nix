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
        in
        {
          default = pkgs.hapanel;
          hapanel = pkgs.hapanel;
          hapanel-egl = pkgs.hapanel-egl;
          desktop = pkgs.hapanel-desktop;
          headless = pkgs.hapanel-headless;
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
              pkgs.alsa-lib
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
              pkgs.alsa-lib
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
          evalModuleWithExtra =
            hapanelExtra: extraModules:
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
                    tokenFile = "/var/lib/panel/ha-token";
                  }
                  // hapanelExtra;
                }
              ]
              ++ extraModules;
            }).config;
          evalModule = extra: evalModuleWithExtra extra [ ];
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
          pipewireCfg =
            evalModuleWithExtra
              {
                # Use a lightweight package so nixos-module can inspect the generated hapanel.toml
                # without building the Go binary.
                package = pkgs.bash;
                audio = {
                  enable = true;
                  volume = 40;
                  muteAtNight = true;
                };
              }
              [
                {
                  services.pipewire = {
                    enable = true;
                    systemWide = true;
                    alsa.enable = true;
                  };
                }
              ];
          pipewireNoAlsaCfg =
            evalModuleWithExtra
              {
                audio.enable = true;
              }
              [
                {
                  services.pipewire = {
                    enable = true;
                    systemWide = true;
                    alsa.enable = false;
                  };
                }
              ];
          zeroVolAudioCfg = evalModule {
            # Use a lightweight package so nixos-module can inspect the generated hapanel.toml
            # without building the Go binary.
            package = pkgs.bash;
            audio = {
              enable = true;
              volume = 0;
            };
          };
          alsaCfg = evalModule {
            audio.enable = true;
          };
          explicitSvc = explicitCfg.systemd.services.hapanel;
          autoSvc = autoCfg.systemd.services.hapanel;
          pipewireSvc = pipewireCfg.systemd.services.hapanel;
          pipewireNoAlsaSvc = pipewireNoAlsaCfg.systemd.services.hapanel;
          zeroVolAudioSvc = zeroVolAudioCfg.systemd.services.hapanel;
          alsaSvc = alsaCfg.systemd.services.hapanel;
          pipewireConfigFile = nixpkgs.lib.last (
            nixpkgs.lib.splitString " --config " pipewireSvc.serviceConfig.ExecStart
          );
          zeroVolAudioConfigFile = nixpkgs.lib.last (
            nixpkgs.lib.splitString " --config " zeroVolAudioSvc.serviceConfig.ExecStart
          );
          refuses = extra: !(builtins.tryEval (evalModule extra).system.build.toplevel.drvPath).success;
          expectations = {
            "token loaded via LoadCredential only" =
              explicitSvc.serviceConfig.LoadCredential == "ha-token:/var/lib/panel/ha-token"
              && !(explicitSvc.environment ? HAPANEL_TOKEN_FILE);
            "service declares StateDirectory for persistent runtime state" =
              explicitSvc.serviceConfig.StateDirectory == "hapanel";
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
              && explicitSvc.serviceConfig.MemoryMax == "256M"
              && explicitSvc.environment.HAPANEL_SCALE_FACTOR == "2.5"
              && !(explicitSvc.environment ? SLINT_BACKEND)
              && !(explicitSvc.environment ? SLINT_SCALE_FACTOR);
            "egl renderer selects hapanel-egl and enables hardware.graphics" =
              autoCfg.services.hapanel.package.pname == "hapanel-egl"
              && autoCfg.hardware.graphics.enable
              && autoSvc.serviceConfig.MemoryMax == "512M"
              && autoSvc.serviceConfig.CacheDirectory == "hapanel"
              && autoSvc.environment.XDG_CACHE_HOME == "/var/cache/hapanel"
              && !(explicitSvc.serviceConfig ? CacheDirectory)
              && !(explicitSvc.environment ? XDG_CACHE_HOME);
            "default haptics auto and audio off keep audio sandboxing closed" =
              explicitCfg.services.hapanel.haptics == "auto"
              && !explicitCfg.services.hapanel.audio.enable
              && !(builtins.elem "pipewire" explicitSvc.serviceConfig.SupplementaryGroups)
              && !(builtins.elem "audio" explicitSvc.serviceConfig.SupplementaryGroups)
              && !(builtins.elem "/dev/snd" explicitSvc.serviceConfig.BindPaths)
              && !(builtins.elem "char-alsa rw" explicitSvc.serviceConfig.DeviceAllow)
              && !(explicitSvc.environment ? PIPEWIRE_RUNTIME_DIR)
              && !(builtins.elem "pipewire.service" explicitSvc.after);
            "system-wide PipeWire audio grants pipewire group and runtime dir without /dev/snd" =
              builtins.elem "pipewire" pipewireSvc.serviceConfig.SupplementaryGroups
              && pipewireSvc.environment.PIPEWIRE_RUNTIME_DIR == "/run/pipewire"
              && builtins.elem "pipewire.service" pipewireSvc.after
              && builtins.elem "wireplumber.service" pipewireSvc.after
              && !(builtins.elem "audio" pipewireSvc.serviceConfig.SupplementaryGroups)
              && !(builtins.elem "/dev/snd" pipewireSvc.serviceConfig.BindPaths)
              && !(builtins.elem "char-alsa rw" pipewireSvc.serviceConfig.DeviceAllow);
            "direct ALSA audio grants audio group and /dev/snd without pipewire" =
              builtins.elem "audio" alsaSvc.serviceConfig.SupplementaryGroups
              && builtins.elem "/dev/snd" alsaSvc.serviceConfig.BindPaths
              && builtins.elem "char-alsa rw" alsaSvc.serviceConfig.DeviceAllow
              && !(builtins.elem "pipewire" alsaSvc.serviceConfig.SupplementaryGroups)
              && !(alsaSvc.environment ? PIPEWIRE_RUNTIME_DIR)
              && !(builtins.elem "pipewire.service" alsaSvc.after);
            "system-wide PipeWire without alsa.enable falls back to direct ALSA" =
              builtins.elem "audio" pipewireNoAlsaSvc.serviceConfig.SupplementaryGroups
              && builtins.elem "/dev/snd" pipewireNoAlsaSvc.serviceConfig.BindPaths
              && builtins.elem "char-alsa rw" pipewireNoAlsaSvc.serviceConfig.DeviceAllow
              && !(builtins.elem "pipewire" pipewireNoAlsaSvc.serviceConfig.SupplementaryGroups)
              && !(pipewireNoAlsaSvc.environment ? PIPEWIRE_RUNTIME_DIR);
            "audio with volume = 0 keeps audio sandboxing open for live unmute" =
              builtins.elem "audio" zeroVolAudioSvc.serviceConfig.SupplementaryGroups
              && builtins.elem "/dev/snd" zeroVolAudioSvc.serviceConfig.BindPaths
              && builtins.elem "char-alsa rw" zeroVolAudioSvc.serviceConfig.DeviceAllow
              && !(builtins.elem "pipewire" zeroVolAudioSvc.serviceConfig.SupplementaryGroups)
              && !(zeroVolAudioSvc.environment ? PIPEWIRE_RUNTIME_DIR);
            "refuses /nix/store tokenFile" = refuses { tokenFile = "/nix/store/fake-token"; };
            "refuses tokenFile under StateDirectory" = refuses {
              tokenFile = "/var/lib/hapanel/ha-token";
            };
            "refuses tokenFile under private StateDirectory" = refuses {
              tokenFile = "/var/lib/private/hapanel/ha-token";
            };
            "refuses nightPercent > dayPercent" = refuses {
              backlight = {
                enable = true;
                dayPercent = 10;
                nightPercent = 20;
              };
            };
            "refuses removed femtovg renderer" = refuses { renderer = "femtovg"; };
            "refuses invalid haptics path" = refuses { haptics = "/tmp/foo"; };
            "refuses empty audio device" = refuses {
              audio = {
                enable = true;
                device = "";
              };
            };
            "refuses audio device = off when audio.enable is true" = refuses {
              audio = {
                enable = true;
                device = "off";
              };
            };
          };
          failures = nixpkgs.lib.attrNames (nixpkgs.lib.filterAttrs (_: ok: !ok) expectations);
        in
        {
          hapanel = pkgs.hapanel;
          hapanel-egl = pkgs.hapanel-egl;
          desktop = pkgs.hapanel-desktop;
          headless = pkgs.hapanel-headless;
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
            ${if failures == [ ] then "" else "exit 1"}
            config_file=${nixpkgs.lib.escapeShellArg pipewireConfigFile}
            grep -Fxq 'haptics = "auto"' "$config_file" || { echo "FAIL: missing haptics in hapanel.toml"; exit 1; }
            grep -Fxq '[audio]' "$config_file" || { echo "FAIL: missing [audio] in hapanel.toml"; exit 1; }
            grep -Fxq 'device = "default"' "$config_file" || { echo "FAIL: missing audio.device in hapanel.toml"; exit 1; }
            grep -Fxq 'volume = 40' "$config_file" || { echo "FAIL: missing audio.volume in hapanel.toml"; exit 1; }
            grep -Fxq 'mute_at_night = true' "$config_file" || { echo "FAIL: missing audio.mute_at_night in hapanel.toml"; exit 1; }
            zero_vol_config_file=${nixpkgs.lib.escapeShellArg zeroVolAudioConfigFile}
            grep -Fxq '[audio]' "$zero_vol_config_file" || { echo "FAIL: missing [audio] in zero-volume hapanel.toml"; exit 1; }
            grep -Fxq 'volume = 0' "$zero_vol_config_file" || { echo "FAIL: missing audio.volume = 0 in zero-volume hapanel.toml"; exit 1; }
            touch $out
          '';
        }
      );
    };
}
