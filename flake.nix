{
  description = "anitui - a terminal anime watch-list";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";
    flake-utils.url = "github:numtide/flake-utils";
  };

  outputs =
    {
      self,
      nixpkgs,
      flake-utils,
    }:
    flake-utils.lib.eachDefaultSystem (
      system:
      let
        pkgs = nixpkgs.legacyPackages.${system};
      in
      {
        packages.default = pkgs.buildGoModule {
          pname = "anitui";
          version = "1.3.0";
          src = ./.;
          proxyVendor = true;
          vendorHash = "sha256-KW8JXdgkXWHunIFiGE1v16S68iI9T3XXw6msZpMUwME=";
        };

        devShells.default = pkgs.mkShell {
          buildInputs = [ pkgs.go ];
        };
      }
    );
}
