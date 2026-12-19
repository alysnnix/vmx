{
  description = "vmx - ephemeral local GitHub Actions runners in isolated microVMs";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";

  outputs = { self, nixpkgs }:
    let
      system = "x86_64-linux";
      pkgs = nixpkgs.legacyPackages.${system};

      runtimeDeps = with pkgs; [
        cloud-hypervisor
        passt
        nftables
        xorriso
        qemu_kvm
        iproute2
      ];

      vmxPkg = pkgs.buildGoModule {
        pname = "vmx";
        version = "0.2.0";
        src = ./.;
        vendorHash = "sha256-99HNwyCfdXwFOczWtV2CQccXyF1+gILC0f1rJZby3os=";
        subPackages = [ "cmd/vmx" "cmd/vmx-server" ];
        nativeBuildInputs = [ pkgs.makeWrapper ];
        postInstall = ''
          wrapProgram $out/bin/vmx \
            --prefix PATH : ${pkgs.lib.makeBinPath runtimeDeps}
        '';
      };
    in {
      packages.${system} = {
        default = vmxPkg;
        vmx = vmxPkg;
      };

      apps.${system} = {
        default = {
          type = "app";
          program = "${vmxPkg}/bin/vmx";
        };
        vmx-server = {
          type = "app";
          program = "${vmxPkg}/bin/vmx-server";
        };
      };

      devShells.${system}.default = pkgs.mkShell {
        packages = [ pkgs.go ] ++ runtimeDeps;
      };
    };
}
