{
  description = "vmx - platform-agnostic ephemeral local CI runners in isolated microVMs";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";

  outputs =
    { self, nixpkgs }:
    let
      supportedSystems = [
        "x86_64-linux"
        "aarch64-linux"
        "aarch64-darwin"
        "x86_64-darwin"
      ];
      forAllSystems = nixpkgs.lib.genAttrs supportedSystems;

      mkVmx =
        system:
        let
          pkgs = nixpkgs.legacyPackages.${system};
          isLinux = pkgs.stdenv.isLinux;
          runtimeDeps = pkgs.lib.optionals isLinux (
            with pkgs;
            [
              cloud-hypervisor
              passt
              nftables
              xorriso
              qemu_kvm
              iproute2
            ]
          );
        in
        pkgs.buildGoModule {
          pname = "vmx";
          version = "0.5.0";
          src = ./.;
          vendorHash = "sha256-99HNwyCfdXwFOczWtV2CQccXyF1+gILC0f1rJZby3os=";
          subPackages = [
            "cmd/vmx"
            "cmd/vmx-server"
          ];
          nativeBuildInputs = pkgs.lib.optionals isLinux [ pkgs.makeWrapper ];
          postInstall = pkgs.lib.optionalString isLinux ''
            wrapProgram $out/bin/vmx \
              --prefix PATH : ${pkgs.lib.makeBinPath runtimeDeps}
          '';
        };
    in
    {
      packages = forAllSystems (
        system:
        let
          vmxPkg = mkVmx system;
        in
        {
          default = vmxPkg;
          vmx = vmxPkg;
        }
      );

      apps = forAllSystems (
        system:
        let
          vmxPkg = self.packages.${system}.vmx;
        in
        {
          default = {
            type = "app";
            program = "${vmxPkg}/bin/vmx";
          };
          vmx-server = {
            type = "app";
            program = "${vmxPkg}/bin/vmx-server";
          };
        }
      );

      overlays.default = final: prev: {
        vmx = self.packages.${final.stdenv.hostPlatform.system}.vmx;
      };

      homeManagerModules = {
        default = import ./nix/home-manager-module.nix self;
        vmx = import ./nix/home-manager-module.nix self;
      };

      devShells = forAllSystems (
        system:
        let
          pkgs = nixpkgs.legacyPackages.${system};
          runtimeDeps = pkgs.lib.optionals pkgs.stdenv.isLinux (
            with pkgs;
            [
              cloud-hypervisor
              passt
              nftables
              xorriso
              qemu_kvm
              iproute2
            ]
          );
        in
        {
          default = pkgs.mkShell {
            packages = [ pkgs.go ] ++ runtimeDeps;
          };
        }
      );
    };
}
