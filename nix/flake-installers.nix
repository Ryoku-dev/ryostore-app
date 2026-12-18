{ pkgs, flakeRef }:
let
  apps = {
    ryotunes = { title = "Ryotunes"; program = "ryotunes"; };
    ryomanager = { title = "RyoManager"; program = "ryomanager"; };
    ryoni = { title = "Ryoni"; program = "ryoni"; };
    ryoport = { title = "Ryoport"; program = "ryoport"; };
  };
in pkgs.lib.mapAttrs' (name: app: pkgs.lib.nameValuePair "install-${name}" (pkgs.writeShellApplication {
  name = "ryostore-app-install-${name}";
  runtimeInputs = [ pkgs.nix pkgs.coreutils pkgs.util-linux pkgs.desktop-file-utils ];
  text = ''
    export RYOSTORE_APP_NAME=${pkgs.lib.escapeShellArg name}
    export RYOSTORE_APP_TITLE=${pkgs.lib.escapeShellArg app.title}
    export RYOSTORE_APP_PROGRAM=${pkgs.lib.escapeShellArg app.program}
    export RYOSTORE_APP_FLAKE=${pkgs.lib.escapeShellArg flakeRef}
    export RYOSTORE_APP_ICON=${builtins.path { path = ../internal/ui/assets + "/${name}.png"; name = "${name}.png"; }}
    ${builtins.readFile ./install-app.sh}
  '';
})) apps
