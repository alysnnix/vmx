self:
{
  config,
  lib,
  pkgs,
  ...
}:
let
  cfg = config.programs.vmx;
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

    systemd.user.services.vmx-watch = lib.mkIf (pkgs.stdenv.isLinux && cfg.watch.enable) {
      Unit = {
        Description = "vmx local CI watcher (${cfg.watch.repo})";
        After = [ "network-online.target" ];
      };
      Service = {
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
      Service = {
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
