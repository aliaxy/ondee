{ pkgs, lib, ... }:
{
  profiles = {
    android.module = {
      languages.java = {
        enable = true;
        jdk.package = pkgs.jdk17;
      };
      packages = [
        pkgs.gradle
        pkgs.detekt
        pkgs.lemminx
      ];
      files.".detekt.yml" = {
        copyMode = "copy";
        yaml = {
          build = {
            maxIssues = 0;
          };
          complexity = {
            ComplexCondition.threshold = 6;
            CyclomaticComplexMethod.threshold = 30;
            LargeClass.threshold = 1000;
            LongMethod.threshold = 280;
            LongParameterList = {
              functionThreshold = 8;
              constructorThreshold = 8;
            };
            NestedBlockDepth.threshold = 6;
            TooManyFunctions = {
              thresholdInFiles = 35;
              thresholdInClasses = 35;
              thresholdInObjects = 35;
            };
          };
          exceptions = {
            InstanceOfCheckForException.active = false;
            SwallowedException.active = false;
            TooGenericExceptionCaught.active = false;
          };
          style = {
            LoopWithTooManyJumpStatements.active = false;
            MagicNumber.active = false;
            MaxLineLength.maxLineLength = 120;
            ReturnCount.active = false;
            ThrowsCount.max = 8;
          };
        };
      };
      treefmt.config = {
        programs.ktfmt.enable = true;
        settings.formatter.ktfmt.options = lib.mkAfter [ "--kotlinlang-style" ];
      };
      git-hooks.hooks.detekt = {
        enable = true;
        name = "detekt";
        entry = "${lib.getExe pkgs.detekt} --build-upon-default-config --config .detekt.yml --input android/app/src/main/kotlin";
        files = "^android/app/src/main/.*\\.kt$";
        pass_filenames = false;
      };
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
