{
  description = "Ryostore desktop application and development environment";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";
    hyperionApps.url = "github:Ryoku-dev/Ryoku-on-NixOS/bc998fd53baeca85356668411c5400d55fb5e405";
  };

  outputs = { self, nixpkgs, hyperionApps, ... }:
    let
      systems = [
        "x86_64-linux"
        "aarch64-linux"
      ];

      forAllSystems = nixpkgs.lib.genAttrs systems;

      packagesFor = forAllSystems (
        system:
        let
          pkgs = nixpkgs.legacyPackages.${system};
          ryostore-app = pkgs.callPackage ./nix/package.nix {
            sourceRevision = self.rev or "development";
            appsFlakeRef = "path:${self.outPath}?narHash=${builtins.replaceStrings [ "+" "=" ] [ "%2B" "%3D" ] self.narHash}";
          };
        in
        {
          default = ryostore-app;
          inherit ryostore-app;
          # the name this package had before it was called Ryostore, kept so a
          # flake or configuration that still asks for it keeps building
          ryomarket = ryostore-app;
          ryostore-hyperion = pkgs.callPackage ./nix/package.nix {
            sourceRevision = self.rev or "development";
            hyperionEdition = true;
            appsFlakeRef = "github:Ryoku-dev/Ryoku-on-NixOS/feature/hyperion-v2-nixos";
          };
        } // nixpkgs.lib.optionalAttrs (system == "x86_64-linux")
          ((import ./nix/ryoku-apps.nix { inherit hyperionApps system; }) // (import ./nix/flake-installers.nix {
            inherit pkgs;
            flakeRef = "path:${self.outPath}?narHash=${builtins.replaceStrings [ "+" "=" ] [ "%2B" "%3D" ] self.narHash}";
          })) // {
          ryostore-nix-helper = ryostore-app.nixHelper;
          ryomarket-nix-helper = ryostore-app.nixHelper;
        }
      );
    in
    {
      packages = packagesFor;
      nixosModules.default = import ./nix/module.nix self;

      apps = forAllSystems (system: {
        default = {
          type = "app";
          program = "${packagesFor.${system}.default}/bin/ryostore-app";
          meta.description = "Launch Ryostore";
        };
      } // nixpkgs.lib.optionalAttrs (system == "x86_64-linux")
        (nixpkgs.lib.genAttrs [ "ryotunes" "ryomanager" "ryoni" "ryoport" "waifu2x-ncnn-vulkan" "qmk-hid" "install-ryotunes" "install-ryomanager" "install-ryoni" "install-ryoport" ]
          (name: { type = "app"; program = nixpkgs.lib.getExe packagesFor.${system}.${name}; })));

      checks = forAllSystems (
        system:
        let
          pkgs = nixpkgs.legacyPackages.${system};
          package = packagesFor.${system}.default;
        in
        {
          ryostore-app = package;
          package-layout = pkgs.runCommand "ryostore-app-package-layout" { } ''
            test -x ${package}/bin/ryostore-app
            test -x ${package}/bin/ryomarket
            test "$(readlink ${package}/bin/ryomarket)" = ryostore-app
            test -x ${package}/bin/ryostore-content
            test -f ${package.content}/share/ryostore/subshells/registry.json
            test -x ${package}/bin/ryostore-portable
            test ! -e ${package}/bin/ryostore-nix
            test -x ${package.nixHelper}/bin/ryostore-nix
            test -f ${package}/share/applications/dev.ryoku.Ryostore.desktop
            test -f ${package}/share/metainfo/dev.ryoku.Ryostore.metainfo.xml
            test -f ${package}/share/icons/hicolor/scalable/apps/dev.ryoku.Ryostore.svg
            touch "$out"
          '';
        } // nixpkgs.lib.optionalAttrs (system == "x86_64-linux") {
          optional-app-layout = pkgs.runCommand "ryostore-app-optional-app-layout" { } ''
            test -x ${packagesFor.${system}.ryotunes}/bin/ryotunes
            test -x ${packagesFor.${system}.ryomanager}/bin/ryomanager
            test -x ${packagesFor.${system}.ryoni}/bin/ryoni
            test -f ${packagesFor.${system}.ryoni}/share/applications/ryoku-ryoni.desktop
            test -x ${packagesFor.${system}.ryoport}/bin/ryoport
            test -x ${packagesFor.${system}.ryoport}/bin/ryovm
            test -x ${packagesFor.${system}.ryoport}/bin/ryossh
            test -x ${packagesFor.${system}.ryotunes}/bin/ryotunesd
            test -x ${packagesFor.${system}.ryotunes}/bin/ryotunes-cli
            test -x ${packagesFor.${system}.waifu2x-ncnn-vulkan}/bin/waifu2x-ncnn-vulkan
            test -x ${packagesFor.${system}.qmk-hid}/bin/qmk_hid
            test -f ${packagesFor.${system}.ryoport}/share/applications/ryoport.desktop
            touch "$out"
          '';
        }
      );

      devShells = forAllSystems (
        system:
        let
          pkgs = nixpkgs.legacyPackages.${system};
        in
        {
          default = pkgs.mkShell {
            nativeBuildInputs = with pkgs; [
              go
              python3
              gnumake
              gcc
              pkg-config
            ];

            buildInputs = with pkgs; [
              wayland

              libxkbcommon

              libx11
              libxcb
              libxcursor
              libxfixes

              libglvnd
              libffi

              vulkan-headers
            ];
          };
        }
      );
    };
}
