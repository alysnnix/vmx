self:
{
  config,
  lib,
  pkgs,
  ...
}:
let
  cfg = config.programs.vmx;
  environment =
    lib.optionalAttrs (cfg.stateDir != null) { VMX_STATE_DIR = cfg.stateDir; }
    // lib.optionalAttrs (cfg.nice != null) { VMX_NICE = toString cfg.nice; };
  unitEnvironment = lib.mapAttrsToList (name: value: "\"${name}=${value}\"") environment;
  defaultPkg = self.packages.${pkgs.stdenv.hostPlatform.system}.vmx;
in
{
  options.programs.vmx = {
    enable = lib.mkEnableOption "vmx ephemeral local CI microVM runner";

    package = lib.mkOption {
      type = lib.types.package;
      default = defaultPkg;
      defaultText = lib.literalExpression "inputs.vmx.packages.\${pkgs.stdenv.hostPlatform.system}.vmx";
      description = "The vmx package to install.";
    };

    stateDir = lib.mkOption {
      type = lib.types.nullOr lib.types.str;
      default = null;
      example = "/mnt/ci/vmx";
      description = ''
        Folder that holds everything vmx writes: images, logs and the disks of
        running jobs. It must already exist: vmx refuses to start without it,
        so an unmounted disk never sends the writes somewhere else. When null,
        images and logs go to the XDG data folder and running jobs to the
        temp folder.
      '';
    };

    nice = lib.mkOption {
      type = lib.types.nullOr (lib.types.ints.between 0 19);
      default = null;
      description = "CPU niceness of every microVM (vmx uses 10 when null).";
    };

    watch = {
      enable = lib.mkEnableOption "systemd user service running vmx watch";

      repo = lib.mkOption {
        type = lib.types.str;
        default = "";
        example = "alysnnix/vmx";
        description = "Repository (owner/repo or URL) watched by vmx watch.";
      };

      maxJobs = lib.mkOption {
        type = lib.types.ints.positive;
        default = 1;
        description = "Maximum concurrent microVM jobs.";
      };

      cpus = lib.mkOption {
        type = lib.types.ints.positive;
        default = 4;
        description = "vCPUs per microVM.";
      };

      mem = lib.mkOption {
        type = lib.types.ints.positive;
        default = 2048;
        description = "Memory in MiB per microVM.";
      };

      cacheJob = lib.mkOption {
        type = lib.types.nullOr lib.types.str;
        default = null;
        example = "test";
        description = ''
          Job that fills the dependency cache of the repository on pushes to
          the default branch. Every other job reads it. Null keeps no cache.
        '';
      };

      cacheSize = lib.mkOption {
        type = lib.types.ints.positive;
        default = 20;
        description = "Maximum size of the dependency cache in GiB.";
      };

      extraArgs = lib.mkOption {
        type = lib.types.listOf lib.types.str;
        default = [ ];
        description = "Additional flags passed to vmx watch.";
      };
    };

    daemon = {
      enable = lib.mkEnableOption "systemd user service running vmx up against a control plane";

      server = lib.mkOption {
        type = lib.types.str;
        default = "";
        example = "https://vmx.example.com";
        description = "Control plane server URL.";
      };

      tokenFile = lib.mkOption {
        type = lib.types.nullOr lib.types.path;
        default = null;
        description = "Path to a file containing the control plane bearer token (e.g. sops-nix or agenix).";
      };

      maxJobs = lib.mkOption {
        type = lib.types.ints.positive;
        default = 1;
        description = "Maximum concurrent microVM jobs.";
      };

      extraArgs = lib.mkOption {
        type = lib.types.listOf lib.types.str;
        default = [ ];
        description = "Additional flags passed to vmx up.";
      };
    };
  };

  config = lib.mkIf cfg.enable {
    assertions = [
      {
        assertion = !cfg.watch.enable || cfg.watch.repo != "";
        message = "programs.vmx.watch.repo must be set when programs.vmx.watch.enable is true.";
      }
      {
        assertion = !cfg.daemon.enable || cfg.daemon.server != "";
        message = "programs.vmx.daemon.server must be set when programs.vmx.daemon.enable is true.";
      }
    ];

    home.packages = [ cfg.package ];
    home.sessionVariables = environment;

    systemd.user.services.vmx-watch = lib.mkIf (pkgs.stdenv.isLinux && cfg.watch.enable) {
      Unit = {
        Description = "vmx local CI watcher (${cfg.watch.repo})";
        After = [ "network-online.target" ];
      };
      Service = lib.optionalAttrs (environment != { }) { Environment = unitEnvironment; } // {
        ExecStart = lib.escapeShellArgs (
          [
            "${cfg.package}/bin/vmx"
            "watch"
            "--max-jobs"
            (toString cfg.watch.maxJobs)
            "--cpus"
            (toString cfg.watch.cpus)
            "--mem"
            (toString cfg.watch.mem)
          ]
          ++ lib.optionals (cfg.watch.cacheJob != null) [
            "--cache-job"
            cfg.watch.cacheJob
            "--cache-size"
            (toString cfg.watch.cacheSize)
          ]
          ++ cfg.watch.extraArgs
          ++ [ cfg.watch.repo ]
        );
        Restart = "on-failure";
        RestartSec = 5;
      };
      Install.WantedBy = [ "default.target" ];
    };

    systemd.user.services.vmx-daemon = lib.mkIf (pkgs.stdenv.isLinux && cfg.daemon.enable) {
      Unit = {
        Description = "vmx control plane daemon (${cfg.daemon.server})";
        After = [ "network-online.target" ];
      };
      Service = lib.optionalAttrs (environment != { }) { Environment = unitEnvironment; } // {
        ExecStart =
          let
            baseArgs = lib.escapeShellArgs (
              [
                "${cfg.package}/bin/vmx"
                "up"
                "--server"
                cfg.daemon.server
                "--max-jobs"
                (toString cfg.daemon.maxJobs)
              ]
              ++ cfg.daemon.extraArgs
            );
          in
          if cfg.daemon.tokenFile != null then
            "${pkgs.runtimeShell} -c 'export VMX_AUTH_TOKEN=$(cat ${lib.escapeShellArg (toString cfg.daemon.tokenFile)}); exec ${baseArgs}'"
          else
            baseArgs;
        Restart = "on-failure";
        RestartSec = 5;
      };
      Install.WantedBy = [ "default.target" ];
    };
  };
}
