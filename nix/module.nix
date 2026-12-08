self:
{ config, lib, pkgs, ... }:
let cfg = config.programs.ryostore-app;
in {
  # programs.ryomarket was this module's name before Ryostore; a configuration
  # that still sets it keeps working and is told to move
  imports = [ (lib.mkRenamedOptionModule [ "programs" "ryomarket" ] [ "programs" "ryostore-app" ]) ];

  options.programs.ryostore-app = {
    enable = lib.mkEnableOption "Ryostore application discovery and management";
    package = lib.mkOption {
      type = lib.types.package;
      default = self.packages.${pkgs.stdenv.hostPlatform.system}.ryostore-app;
      description = "Ryostore package to install.";
    };
  };
  config = lib.mkIf cfg.enable {
    environment.systemPackages = [ cfg.package ];
  };
}
