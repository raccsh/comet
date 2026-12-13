{
  description = "comet - a single-binary journal. Dev flake: tooling + optional VHS showcase.";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";

  outputs = { self, nixpkgs }:
    let
      systems = [ "x86_64-linux" "aarch64-linux" "x86_64-darwin" "aarch64-darwin" ];
      forAllSystems = nixpkgs.lib.genAttrs systems;
    in
    {
      # nix build .            static comet binary for the host system
      # nix build .#comet386   cross-built linux/386 binary (pure Go: no cross
      #                        toolchain needed, GOARCH does the work)
      # nix run .              build & start the TUI (needs a config, see README)
      packages = forAllSystems (system:
        let
          pkgs = nixpkgs.legacyPackages.${system};
          # mk builds comet. goarch = null means "native host"; otherwise it
          # cross-builds a linux/<goarch> binary. The Go binary inside every
          # package is named "comet" (it follows the module path), only the
          # nix package name differs - that is what `nix build .#<name>` and
          # `nix profile install github:raccsh/comet#<name>` select.
          mk = { name ? "comet", goarch ? null }:
            pkgs.buildGoModule {
              pname = name;
              version = "0.3.1";
              src = ./.;

              # Hash of the fetched dependency tree (from go.sum). Only changes
              # when go.mod/go.sum change.
              vendorHash = "sha256-sDiLEcBE6qw6bM0+AlyAN47W1f7wySG8vYcCTrbIQSU=";

              env = { CGO_ENABLED = "0"; }
                // (if goarch == null then { }
                    else { GOOS = "linux"; GOARCH = goarch; });
              ldflags = [ "-s" "-w" ];

              # Cross-built test binaries cannot execute on the host (no
              # emulator wired up), so checks run on the native build only.
              # The full vet+test gate stays in build.sh / `go test ./...`.
              doCheck = goarch == null;

              meta = with pkgs.lib; {
                description = "A single-binary journal: plain text in, plain text out";
                license = licenses.gpl3Only;
                mainProgram = "comet";
                platforms = platforms.unix;
              };
            };
        in rec {
          comet = mk { };
          comet386 = mk { name = "comet386"; goarch = "386"; };
          comet-arm = mk { name = "comet-arm"; goarch = "arm"; };
          comet-arm64 = mk { name = "comet-arm64"; goarch = "arm64"; };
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
