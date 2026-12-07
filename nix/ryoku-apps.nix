{ hyperionApps, system }:
{
  inherit (hyperionApps.packages.${system})
    ryotunes
    ryomanager
    ryoport
    waifu2x-ncnn-vulkan
    qmk-hid
    ;
}
