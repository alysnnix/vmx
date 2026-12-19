{
  description = "vmx - ephemeral local GitHub Actions runners in isolated microVMs";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";

  outputs = { self, nixpkgs }:
    let
      system = "x86_64-linux";
      pkgs = nixpkgs.legacyPackages.${system};
    in {
      devShells.${system}.default = pkgs.mkShell {
        packages = with pkgs; [
          go
          cloud-hypervisor
          passt
          nftables
          xorriso
          qemu_kvm
        ];
      };
    };
}
