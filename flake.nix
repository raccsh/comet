{
  description = "comet — a single-binary journal. Dev flake: tooling + optional VHS showcase.";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";

  outputs = { self, nixpkgs }:
    let
      systems = [ "x86_64-linux" "aarch64-linux" "x86_64-darwin" "aarch64-darwin" ];
      forAllSystems = nixpkgs.lib.genAttrs systems;
    in
    {
      # nix build .          static comet binary
      # nix run .            build & start the TUI
      packages = forAllSystems (system:
        let pkgs = nixpkgs.legacyPackages.${system}; in rec {
          comet = pkgs.buildGoModule {
            pname = "comet";
            version = "0.3.1";
            src = ./.;

            # Hash of the fetched dependency tree (from go.sum). Only changes
            # when go.mod/go.sum change.
            vendorHash = "sha256-sDiLEcBE6qw6bM0+AlyAN47W1f7wySG8vYcCTrbIQSU=";

            env.CGO_ENABLED = "0";
            ldflags = [ "-s" "-w" ];

            meta = with pkgs.lib; {
              description = "A single-binary journal: plain text in, plain text out";
              license = licenses.gpl3Only;
              mainProgram = "comet";
              platforms = platforms.unix;
            };
          };
          default = comet;
        });

      devShells = forAllSystems (system:
        let pkgs = nixpkgs.legacyPackages.${system}; in {
          # nix develop — hack on comet
          default = pkgs.mkShell {
            packages = [ pkgs.go pkgs.gopls ];
          };

          # nix develop .#vhs — the showcase shell: flake-built comet on PATH
          # (built from this source tree on entry), plus vhs (ttyd/ffmpeg),
          # vim (demo editor) and less (demo pager).
          # NOTE: reference pkgs.vhs explicitly — `with pkgs;` here would
          # resolve `vhs` to this shell itself (rec-attr shadowing).
          vhs = pkgs.mkShell {
            packages = [ self.packages.${system}.comet pkgs.vhs pkgs.vim pkgs.less ];
          };
        });
    };
}
