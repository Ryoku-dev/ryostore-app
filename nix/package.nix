{
  lib,
  appsFlakeRef ? "",
  hyperionEdition ? false,
  sourceRevision ? "development",
  buildGoModule,
  makeWrapper,
  pkg-config,
  jq,
  bash,
  wayland,
  libxkbcommon,
  libx11,
  libxcb,
  libxcursor,
  libxfixes,
  libglvnd,
  libffi,
  vulkan-headers,
  vulkan-loader,
}:

buildGoModule rec {
  pname = "ryomarket";
  version = lib.removeSuffix "\n" (builtins.readFile ../VERSION);
  src = lib.cleanSource ../.;

  vendorHash = "sha256-MNTX3z1Cww1+8dPpuLXjO62YKTQkJDagVUsK135+UCA=";

  ldflags = [ "-s" "-w" "-X main.version=${version}" "-X main.revision=${sourceRevision}" "-X main.updateMode=nix" ];

  outputs = [ "out" "nixHelper" "content" ];
  subPackages = [
    "cmd/ryomarket"
    "cmd/ryomarket-portable"
    "cmd/ryomarket-nix"
    "cmd/ryostore-content"
  ];

  nativeBuildInputs = [
    pkg-config
    makeWrapper
  ];

  nativeCheckInputs = [ jq bash ];

  buildInputs = [
    wayland
    libxkbcommon
    libx11
    libxcb
    libxcursor
    libxfixes
    libglvnd
    libffi
    vulkan-headers
    vulkan-loader
  ];

  postInstall = ''
    mkdir -p "$content/share/ryostore"
    cp -r content/. "$content/share/ryostore/"
    cmp internal/desktopcatalog/registry.json "$content/share/ryostore/subshells/registry.json"
    cmp internal/desktopcatalog/fastfetch.json "$content/share/ryostore/fastfetch/registry.json"
    cmp internal/desktopcatalog/lockscreens.json "$content/share/ryostore/lockscreens/registry.json"
    RYOSTORE_SHIPPED_ROOT="$PWD/cmd/ryostore-content/testdata" "$out/bin/ryostore-content" verify "$content/share/ryostore"
    install -Dm644 internal/ui/assets/FLATPAK-ATTRIBUTION.txt "$out/share/licenses/ryomarket/FLATPAK-ATTRIBUTION.txt"
    install -Dm644 cmd/ryostore-content/LICENSE "$out/share/licenses/ryomarket/Content-engine-LICENSE"
    install -Dm644 internal/ui/assets/NIX-SNOWFLAKE-ATTRIBUTION.txt "$out/share/licenses/ryomarket/NIX-SNOWFLAKE-ATTRIBUTION.txt"
    install -Dm644 third_party/lithic/fonts/Geologica-OFL.txt "$out/share/licenses/ryomarket/Geologica-OFL.txt"
    install -Dm644 third_party/lithic/fonts/MartianMono-OFL.txt "$out/share/licenses/ryomarket/MartianMono-OFL.txt"
    install -Dm644 third_party/lithic/LICENSE "$out/share/licenses/ryomarket/Lithic-LICENSE"
    install -Dm644 internal/ui/assets/FRAUNCES-OFL.txt "$out/share/licenses/ryomarket/FRAUNCES-OFL.txt"
    install -Dm644 internal/ui/assets/SPACE-GROTESK-OFL.txt \
      "$out/share/licenses/ryomarket/SPACE-GROTESK-OFL.txt"
    install -Dm644 packaging/dev.ryoku.Ryomarket.desktop \
      "$out/share/applications/dev.ryoku.Ryomarket.desktop"
    install -Dm644 packaging/dev.ryoku.Ryomarket.metainfo.xml \
      "$out/share/metainfo/dev.ryoku.Ryomarket.metainfo.xml"
    install -Dm644 assets/ryomarket.svg \
      "$out/share/icons/hicolor/scalable/apps/dev.ryoku.Ryomarket.svg"

    install -Dm755 "$out/bin/ryomarket-nix" \
      "$nixHelper/bin/ryomarket-nix"
    rm "$out/bin/ryomarket-nix"
  '';

  postFixup = ''
    wrapProgram "$out/bin/ryomarket" \
      --set RYOMARKET_APPS_FLAKE "${appsFlakeRef}" \
      --set RYOMARKET_EDITION "${if hyperionEdition then "hyperion" else "default"}" \
      --set RYOSTORE_CONTENT_ROOT "$content/share/ryostore" \
      --set RYOSTORE_CONTENT_HELPER "$out/bin/ryostore-content" \
      --prefix LD_LIBRARY_PATH : "${lib.makeLibraryPath [
        wayland
        libxkbcommon
        libx11
        libxcb
        libxcursor
        libxfixes
        libglvnd
        vulkan-loader
      ]}"
  '';

  meta = {
    description = "Ryoku-native application marketplace";
    homepage = "https://github.com/Ryoku-dev/ryostore-attempt-3";
    license = lib.licenses.gpl3Only;
    platforms = lib.platforms.linux;
    mainProgram = "ryomarket";
  };
}
