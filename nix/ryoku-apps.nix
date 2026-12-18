{ hyperionApps, system }:
{
  inherit (hyperionApps.packages.${system})
    ryotunes
    ryomanager
    ryoni
    ryoport
    waifu2x-ncnn-vulkan
    qmk-hid
    ;
}
