{ pkgs, lib, ... }:
{
  profiles = {
    android.module = {
      languages.java = {
        enable = true;
        jdk.package = pkgs.jdk17;
      };
      packages = [ pkgs.gradle ];
      android = {
        enable = true;
        platforms.version = [ "35" ];
        buildTools.version = [ "35.0.0" ];
        cmake.version = [ ];
        emulator.enable = false;
        sources.enable = false;
        systemImages.enable = false;
        ndk.enable = false;
        googleAPIs.enable = false;
        googleTVAddOns.enable = false;
        extras = [ ];
      };
    };

    ci.module = {
      env = {
        CI = "true";
        CGO_ENABLED = "0";
      };
      difftastic.enable = lib.mkForce false;
      claude.code.enable = lib.mkForce false;
    };
  };
}
