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
    haptics = cfg.haptics;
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
  }
  // lib.optionalAttrs cfg.audio.enable {
    audio = {
      device = cfg.audio.device;
      volume = cfg.audio.volume;
      mute_at_night = cfg.audio.muteAtNight;
    };
  };
  configFile = tomlFormat.generate "hapanel.toml" configData;
  explicitBacklight = cfg.backlight.enable && cfg.backlight.device != "auto";
  autoBacklight = cfg.backlight.enable && cfg.backlight.device == "auto";
  useSystemPipeWire =
    cfg.audio.enable
    && config.services.pipewire.enable
    && config.services.pipewire.systemWide
    && config.services.pipewire.alsa.enable;
  useDirectAlsa = cfg.audio.enable && !useSystemPipeWire;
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
      example = "/var/lib/panel/ha-token";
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
      description = "MyGo Linux DRM renderer backend (`software` dumb buffers, or `egl` OpenGL ES + GBM).";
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

    haptics = lib.mkOption {
      type = lib.types.str;
      default = "auto";
      example = "/dev/input/event4";
      description = ''
        Haptics evdev device path under `/dev/input/event*`, `"auto"` to detect a force-feedback
        device, or `"off"` to disable haptic feedback.
      '';
    };

    audio = {
      enable = lib.mkEnableOption "synthesized UI audio feedback";

      device = lib.mkOption {
        type = lib.types.str;
        default = "default";
        example = "default";
        description = "ALSA PCM device name for synthesized UI audio feedback.";
      };

      volume = lib.mkOption {
        type = lib.types.ints.between 0 100;
        default = 40;
        description = ''
          Initial audio feedback volume percentage (0..=100). Live changes made via the Stats page
          slider or hardware volume keys are persisted in `/var/lib/hapanel/state.json` and take
          precedence over this value on subsequent starts unless overridden via CLI/env.
        '';
      };

      muteAtNight = lib.mkOption {
        type = lib.types.bool;
        default = true;
        description = "Mute audio feedback at night while keeping haptics active.";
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
        assertion =
          lib.hasPrefix "/" cfg.tokenFile
          && !(lib.hasPrefix "/nix/store/" cfg.tokenFile)
          && !(lib.hasPrefix "/var/lib/hapanel/" cfg.tokenFile)
          && !(lib.hasPrefix "/var/lib/private/hapanel/" cfg.tokenFile);
        message = "services.hapanel.tokenFile must be an absolute host path outside /nix/store and /var/lib/(private/)hapanel (reserved for StateDirectory=hapanel).";
      }
      {
        assertion = !cfg.backlight.enable || cfg.backlight.nightPercent <= cfg.backlight.dayPercent;
        message = "services.hapanel.backlight.nightPercent must be <= dayPercent.";
      }
      {
        assertion = !explicitBacklight || lib.hasPrefix "/sys/class/backlight/" cfg.backlight.device;
        message = "services.hapanel.backlight.device must be \"auto\" or a /sys/class/backlight/<name> path.";
      }
      {
        assertion =
          cfg.haptics == "auto" || cfg.haptics == "off" || lib.hasPrefix "/dev/input/event" cfg.haptics;
        message = "services.hapanel.haptics must be \"auto\", \"off\", or a /dev/input/event* path.";
      }
      {
        assertion =
          !cfg.audio.enable || (lib.trim cfg.audio.device != "" && lib.trim cfg.audio.device != "off");
        message = "services.hapanel.audio.device must not be empty or \"off\" when services.hapanel.audio.enable is true.";
      }
    ];

    hardware.graphics.enable = lib.mkDefault (cfg.renderer == "egl");

    services.udev.extraRules = lib.mkIf cfg.backlight.enable ''
      ACTION=="add", SUBSYSTEM=="backlight", RUN+="${pkgs.coreutils}/bin/chgrp video /sys$devpath/brightness", RUN+="${pkgs.coreutils}/bin/chmod g+w /sys$devpath/brightness"
    '';

    systemd.services.hapanel = {
      description = "hapanel native Home Assistant wall panel";
      wantedBy = [ "multi-user.target" ];
      after = [
        "network-online.target"
      ]
      ++ lib.optionals useSystemPipeWire [
        "pipewire.service"
        "wireplumber.service"
      ];
      wants = [ "network-online.target" ];
      unitConfig = {
        ConditionPathExists = cfg.tokenFile;
      };
      environment =
        lib.optionalAttrs (cfg.scaleFactor != null) {
          HAPANEL_SCALE_FACTOR = builtins.toJSON cfg.scaleFactor;
        }
        // lib.optionalAttrs (cfg.renderer == "egl") {
          HAPANEL_GPU = "1";
          XDG_CACHE_HOME = "/var/cache/hapanel";
        }
        // lib.optionalAttrs useSystemPipeWire {
          PIPEWIRE_RUNTIME_DIR = "/run/pipewire";
        };
      serviceConfig = {
        Type = "notify";
        ExecStart = "${lib.getExe cfg.package} --config ${configFile}";
        WatchdogSec = 60;
        Restart = "always";
        RestartSec = 2;
        LoadCredential = "ha-token:${cfg.tokenFile}";
        DynamicUser = true;
        StateDirectory = "hapanel";
        SupplementaryGroups = [
          "video"
          "render"
          "input"
        ]
        ++ lib.optionals useSystemPipeWire [ "pipewire" ]
        ++ lib.optionals useDirectAlsa [ "audio" ];
        PrivateDevices = true;
        BindPaths = [
          "/dev/dri"
          "/dev/input"
        ]
        ++ lib.optionals useDirectAlsa [ "/dev/snd" ];
        DeviceAllow = lib.mkDefault (
          [
            "char-drm rw"
            "char-input rw"
          ]
          ++ lib.optionals useDirectAlsa [ "char-alsa rw" ]
        );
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
