# Nix packaging

Ryostore is packaged with `buildGoModule`, a fixed dependency hash and the required Wayland/X11 graphics libraries. A desktop entry, icon, AppStream metadata and font licenses are installed with the client.

## Public outputs

- `packages.<system>.default` and `.ryostore-app`: the desktop client.
- `packages.<system>.ryostore-nix-helper`: the separate legacy privileged helper, not included in the default package or NixOS module.
- `nixosModules.default`: `programs.ryostore-app.enable` and an optional package override.
- On x86_64-linux: Hyperion `ryotunes`, `ryomanager`, `ryoni`, `ryoport`, `waifu2x-ncnn-vulkan` and `qmk-hid` packages and direct launch apps. The four GUI apps retain their managed installer commands.

The optional apps use the official Hyperion NixOS package set. Public flake outputs pin a tested revision; the store installs from the Hyperion branch into the user's Nix profile, allowing normal profile upgrades. This applies to every x86_64 Linux edition with Nix available. RyoMotion is retired, and Rashin and the store itself are delivered with the Hyperion desktop rather than installed as legacy optional apps. Do not force the package source to follow the host's nixpkgs. Application closures are not added to the base desktop.

## Direct system declaration

With `ryostore-app` in your flake's outputs arguments:

```nix
environment.systemPackages = [
  ryostore-app.packages.${pkgs.stdenv.hostPlatform.system}.ryostore-app
];
```

For optional applications, use the corresponding package output in the module that owns your app choices. Keep the flake locked. Ryostore's configuration guidance does not mutate configuration or trigger a rebuild.

## Managed flake installs

`nix run github:Ryoku-dev/ryostore-app#install-<name>` creates a separate profile generation under `$XDG_STATE_HOME/ryostore-app/flake-apps/<name>`. It builds before publishing the active generation, then registers desktop and command links. Existing unrelated files are never overwritten. `-- --remove` removes only the managed installation, retaining the application's own data.

The managed CLI installers retain the pinned app package set. The store itself uses the normal user profile to match Hyperion's shipped-app service. Older separately managed installations are not automatically removed or migrated. No system rebuild is involved.

## Validation

```sh
nix develop -c go test ./...
nix develop -c go vet ./...
nix develop -c python3 scripts/test-flake-installer.py
nix build .#checks.x86_64-linux.package-layout
```

CI evaluates flake outputs, runs the Go and installer tests, and builds the client package layout. Individual application builds and fresh-profile runtime tests are needed when changing app recipes. Model authentication, Spotify authentication, display/GPU behavior and KVM setup need runtime verification on suitable systems.
