{
  description = "develop go-vtt";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixpkgs-unstable";
    # Go patch releases reach the stable branch before nixpkgs-unstable
    # (unstable goes through staging), so the toolchain is taken from here.
    nixpkgs-stable.url = "github:NixOS/nixpkgs/nixos-26.05";
  };

  outputs =
    { nixpkgs, nixpkgs-stable, ... }:
    let
      inherit (nixpkgs) lib;

      forAllSystems = lib.genAttrs (import ./nix/systems.nix);

      # go.mod requires 1.27, which is newer than the nixpkgs default `go`.
      goFor = system: nixpkgs-stable.legacyPackages.${system}.go_1_27;
    in
    {
      formatter = forAllSystems (system: nixpkgs.legacyPackages.${system}.nixfmt-tree);

      devShells = forAllSystems (
        system:
        let
          pkgs = nixpkgs.legacyPackages.${system};
        in
        {
          default = pkgs.mkShellNoCC {
            packages = [
              (goFor system)
              pkgs.gopls
              pkgs.gotools
              pkgs.golangci-lint
              pkgs.govulncheck
              pkgs.just
            ];

            shellHook = ''
              unset GOROOT GOTOOLDIR
              echo "⚡ $(go version)"
            '';
          };
        }
      );
    };
}
