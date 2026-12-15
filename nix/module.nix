{ self }:
{
  config,
  lib,
  pkgs,
  ...
}:
let
  cfg = config.services.hapanel;
  tomlFormat = pkgs.formats.toml { };
  configData = {
    url = cfg.url;
    stats = cfg.stats;
    battery = cfg.battery;
  }
  // lib.optionalAttrs (cfg.dashboard != null) {
    dashboard = cfg.dashboard;
  }
  // lib.optionalAttrs cfg.backlight.enable {
    backlight = {
      device = cfg.backlight.device;
      day_percent = cfg.backlight.dayPercent;
      night_percent = cfg.backlight.nightPercent;
    };
  };
  configFile = tomlFormat.generate "hapanel.toml" configData;
  explicitBacklight = cfg.backlight.enable && cfg.backlight.device != "auto";
  autoBacklight = cfg.backlight.enable && cfg.backlight.device == "auto";
  defaultPkg =
    if cfg.renderer == "egl" then
      self.packages.${pkgs.stdenv.hostPlatform.system}.hapanel-egl
    else
      self.packages.${pkgs.stdenv.hostPlatform.system}.hapanel;
in
{
  options.services.hapanel = {
    enable = lib.mkEnableOption "hapanel native Home Assistant wall panel kiosk";

    package = lib.mkOption {
      type = lib.types.package;
      default = defaultPkg;
      defaultText = lib.literalExpression "hapanel.packages.\${pkgs.stdenv.hostPlatform.system}.hapanel (or hapanel-egl when renderer == \"egl\")";
      description = "The hapanel package to run.";
    };

    url = lib.mkOption {
      type = lib.types.str;
      example = "https://homeassistant.local:8123";
      description = "Home Assistant URL (https://, http://, wss://, or ws://).";
    };

    tokenFile = lib.mkOption {
      type = lib.types.str;
      example = "/var/lib/hapanel/ha-token";
      description = ''
        Absolute path on the host to a file containing the Home Assistant long-lived access token.
        Loaded via systemd LoadCredential so it never enters the Nix store or service environment.
      '';
    };

    dashboard = lib.mkOption {
      type = lib.types.nullOr lib.types.str;
      default = null;
      example = "dashboard-panel";
      description = "Home Assistant dashboard url_path. Omit to use the default dashboard.";
    };

    renderer = lib.mkOption {
      type = lib.types.enum [
        "software"
        "egl"
      ];
      default = "software";
      description = "LVGL Linux DRM renderer backend (`software` dumb buffers, or `egl` OpenGL ES + GBM).";
    };

    scaleFactor = lib.mkOption {
      type = lib.types.nullOr lib.types.float;
      default = null;
      example = 2.5;
      description = "Optional logical UI scale factor (`HAPANEL_SCALE_FACTOR`).";
    };

    stats = lib.mkOption {
      type = lib.types.bool;
      default = true;
      description = "Show the host stats page after the Home Assistant views.";
    };

    battery = lib.mkOption {
      type = lib.types.str;
      default = "auto";
      description = ''
        Power supply directory under `/sys/class/power_supply`, `"auto"` to detect a system
        battery, or `"off"` to disable battery reporting.
      '';
    };

    backlight = {
      enable = lib.mkEnableOption "automatic backlight brightness control";

      device = lib.mkOption {
        type = lib.types.str;
        default = "auto";
        example = "/sys/class/backlight/backlight";
        description = ''
          Backlight directory under `/sys/class/backlight`, or `"auto"` to select the first
          writable backlight device.
        '';
      };

      dayPercent = lib.mkOption {
        type = lib.types.ints.between 1 100;
        default = 100;
        description = "Daytime backlight percentage (1..=100).";
      };

      nightPercent = lib.mkOption {
        type = lib.types.ints.between 0 100;
        default = 20;
        description = "Nighttime idle backlight percentage (0..=100, must be <= dayPercent).";
      };
    };

    disableGetty = lib.mkOption {
      type = lib.types.bool;
      default = true;
      description = "Disable getty@tty1 and autovt@tty1 so a login prompt never paints over the kiosk.";
    };
  };

  config = lib.mkIf cfg.enable {
    assertions = [
      {
        assertion = lib.hasPrefix "/" cfg.tokenFile && !(lib.hasPrefix "/nix/store/" cfg.tokenFile);
        message = "services.hapanel.tokenFile must be an absolute host path outside /nix/store.";
      }
      {
        assertion = !cfg.backlight.enable || cfg.backlight.nightPercent <= cfg.backlight.dayPercent;
        message = "services.hapanel.backlight.nightPercent must be <= dayPercent.";
      }
      {
        assertion = !explicitBacklight || lib.hasPrefix "/sys/class/backlight/" cfg.backlight.device;
        message = "services.hapanel.backlight.device must be \"auto\" or a /sys/class/backlight/<name> path.";
      }
    ];

    hardware.graphics.enable = lib.mkDefault (cfg.renderer == "egl");

    services.udev.extraRules = lib.mkIf cfg.backlight.enable ''
      ACTION=="add", SUBSYSTEM=="backlight", RUN+="${pkgs.coreutils}/bin/chgrp video /sys$devpath/brightness", RUN+="${pkgs.coreutils}/bin/chmod g+w /sys$devpath/brightness"
    '';

    systemd.services.hapanel = {
      description = "hapanel native Home Assistant wall panel";
      wantedBy = [ "multi-user.target" ];
      after = [ "network-online.target" ];
      wants = [ "network-online.target" ];
      unitConfig = {
        ConditionPathExists = cfg.tokenFile;
      };
      environment =
        lib.optionalAttrs (cfg.scaleFactor != null) {
          HAPANEL_SCALE_FACTOR = builtins.toJSON cfg.scaleFactor;
        }
        // lib.optionalAttrs (cfg.renderer == "egl") {
          XDG_CACHE_HOME = "/var/cache/hapanel";
        };
      serviceConfig = {
        Type = "notify";
        ExecStart = "${lib.getExe cfg.package} --config ${configFile}";
        WatchdogSec = 60;
        Restart = "always";
        RestartSec = 2;
        LoadCredential = "ha-token:${cfg.tokenFile}";
        DynamicUser = true;
        SupplementaryGroups = [
          "video"
          "render"
          "input"
        ];
        PrivateDevices = true;
        BindPaths = [
          "/dev/dri"
          "/dev/input"
        ];
        DeviceAllow = lib.mkDefault [
          "char-drm rw"
          "char-input rw"
        ];
        # libinput discovers touch devices through udev's netlink socket.
        RestrictAddressFamilies = [
          "AF_INET"
          "AF_INET6"
          "AF_UNIX"
          "AF_NETLINK"
        ];
        CapabilityBoundingSet = "";
        NoNewPrivileges = true;
        ProtectSystem = "strict";
        ProtectHome = true;
        PrivateTmp = true;
        ProtectKernelTunables = !autoBacklight;
        ProtectKernelModules = true;
        ProtectKernelLogs = true;
        ProtectControlGroups = true;
        ProtectClock = true;
        ProtectHostname = true;
        RestrictNamespaces = true;
        RestrictRealtime = true;
        LockPersonality = true;
        SystemCallArchitectures = "native";
        MemoryMax = lib.mkDefault (if cfg.renderer == "egl" then "512M" else "256M");
      }
      // lib.optionalAttrs (cfg.renderer == "egl") {
        CacheDirectory = "hapanel";
      }
      // lib.optionalAttrs explicitBacklight {
        ReadWritePaths = [ "${cfg.backlight.device}/brightness" ];
      }
      // lib.optionalAttrs autoBacklight {
        ReadWritePaths = [ "/sys/devices" ];
      };
    };

    systemd.services."getty@tty1".enable = lib.mkIf cfg.disableGetty false;
    systemd.services."autovt@tty1".enable = lib.mkIf cfg.disableGetty false;
  };
}
