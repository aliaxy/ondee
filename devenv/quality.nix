{
  pkgs,
  lib,
  config,
  ...
}:
let
  biomeSettings = {
    formatter = {
      indentStyle = "space";
      indentWidth = 2;
      lineWidth = 100;
    };
    javascript.formatter = {
      quoteStyle = "double";
      semicolons = "always";
      trailingCommas = "all";
    };
  };
in
{
  files = {
    ".golangci.yml" = {
      copyMode = "copy";
      yaml = {
        version = "2";
        run.relative-path-mode = "gomod";
        linters = {
          default = "standard"; # errcheck, govet, ineffassign, staticcheck, unused
          enable = [
            # Correctness & error handling
            "durationcheck"
            "errname"
            "errorlint"
            "nilerr"
            "nilnil"
            "predeclared"
            "unconvert"
            "unparam"
            # Resource, network & context hygiene (no leaks / clean idle shutdown)
            "bodyclose"
            "contextcheck"
            "fatcontext"
            "noctx"
            # Security & performance
            "gocritic"
            "gosec"
            # Style & hygiene (formatting stays in treefmt/gofumpt)
            "copyloopvar"
            "intrange"
            "misspell"
            "modernize"
            "nolintlint"
            "revive"
          ];
          settings = {
            errcheck.check-type-assertions = true;
            govet.enable = [
              "nilness"
              "unusedwrite"
            ];
            gocritic.enabled-tags = [
              "diagnostic"
              "performance"
            ];
            gosec.excludes = [
              "G104" # already covered by errcheck
            ];
            misspell.locale = "US";
            nolintlint = {
              require-explanation = true;
              require-specific = true;
            };
          };
          exclusions = {
            generated = "lax";
            presets = [
              "common-false-positives"
              "std-error-handling"
            ];
            rules = [
              {
                path = "_test\\.go$";
                linters = [
                  "bodyclose"
                  "errcheck"
                  "gosec"
                  "noctx"
                  "revive"
                ];
              }
            ];
          };
        };
        issues = {
          max-issues-per-linter = 0;
          max-same-issues = 0;
        };
      };
    };

    "biome.json" = {
      copyMode = "copy";
      json = biomeSettings;
    };

    ".zed/settings.json" = {
      copyMode = "copy";
      json = {
        lsp.nixd.settings.nixd = {
          nixpkgs.expr = "let resolved = import ./.devenv/bootstrap/resolve-lock.nix { src = ./.; lockFilePath = ./devenv.lock; system = builtins.currentSystem; }; in import resolved.inputs.nixpkgs { system = builtins.currentSystem; }";
          options.devenv.expr = ''let resolved = import ./.devenv/bootstrap/resolve-lock.nix { src = ./.; lockFilePath = ./devenv.lock; system = builtins.currentSystem; }; pkgs = import resolved.inputs.nixpkgs { system = builtins.currentSystem; }; in (pkgs.lib.evalModules { specialArgs = { inherit pkgs; inherit (resolved) inputs; }; modules = [ "''${resolved.inputs.devenv}/top-level.nix" ]; }).options'';
        };
      };
    };
  };

  treefmt = {
    enable = true;
    config = {
      programs = {
        gofumpt.enable = true;
        nixfmt.enable = true;
        biome = {
          enable = true;
          formatCommand = "format";
          settings = biomeSettings;
        };
        yamlfmt = {
          enable = true;
          settings.formatter = {
            type = "basic";
            indent = 2;
            retain_line_breaks_single = true;
            pad_line_comments = 1;
            include_document_start = false;
          };
        };
        rumdl-format.enable = true;
      };
      settings = {
        formatter.biome.options = lib.mkForce [
          "format"
          "--write"
          "--no-errors-on-unmatched"
        ];
        formatter.rumdl-format.options = lib.mkAfter [
          "--config"
          "line-length = 120"
          "--config"
          ''disable = ["MD033", "MD041"]''
          "--config"
          ''extend-enable = ["MD060", "MD089"]''
          "--config"
          ''MD060.style = "aligned"''
        ];
        global.excludes = [
          ".devenv/**"
          ".direnv/**"
          ".claude/**"
          ".devcontainer/**"
          ".zed/**"
          ".golangci.yml"
          ".detekt.yml"
          ".pre-commit-config.yaml"
          "biome.json"
          ".env*"
          "*.lock"
          "bin/**"
          "dist/**"
          "android/build/**"
          "android/app/build/**"
          "android/.gradle/**"
          "android/gradle/wrapper/**"
        ];
      };
    };
  };

  packages = lib.optionals (!config.container.isBuilding) (
    lib.attrValues config.treefmt.config.build.programs
  );

  git-hooks.hooks = {
    treefmt.enable = true;
    ripsecrets.enable = true;
    detect-private-keys.enable = true;
    shellcheck = {
      enable = true;
      excludes = [ "^\\.envrc$" ];
    };
    go-vet = {
      enable = true;
      name = "go-vet";
      entry = "sh -c 'cd server && ${lib.getExe' config.languages.go.package "go"} vet ./...'";
      files = "^server/.*\\.go$";
      pass_filenames = false;
    };
    golangci-lint = {
      enable = true;
      name = "golangci-lint";
      entry = "sh -c 'cd server && PATH=\"${config.languages.go.package}/bin:$PATH\" ${lib.getExe pkgs.golangci-lint} run --config ../.golangci.yml ./...'";
      files = "^server/.*\\.go$";
      pass_filenames = false;
    };
  };

  difftastic.enable = true;

  claude.code = {
    enable = true;
    permissions.rules = {
      Read.deny = [
        ".env"
        ".env.*"
        "*.pem"
        "*.key"
        "*.jks"
        "*.keystore"
        "*.pk8"
      ];
      Edit.deny = [
        ".env"
        ".env.*"
        "*.pem"
        "*.key"
        "*.jks"
        "*.keystore"
        "*.pk8"
      ];
    };
  };

  cachix = {
    enable = true;
    pull = [ "devenv" ];
  };
}
