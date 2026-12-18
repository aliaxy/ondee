{
  pkgs,
  lib,
  config,
  ...
}:
{
  name = "ondee";

  languages.go = {
    enable = true;
    delve.enable = true;
    lsp.enable = true; # gopls
  };

  packages = lib.optionals (!config.container.isBuilding) [
    pkgs.golangci-lint
    pkgs.golangci-lint-langserver
    pkgs.yaml-language-server
    pkgs.curl
    pkgs.jq
  ];

  env = {
    ONDEE_ENV = "development";
    CGO_ENABLED = lib.mkDefault "0";
  };

  enterShell = ''
    echo "ondee dev shell (Go $(go version | awk '{print $3}'))"
    echo "  default profile: Go server, lint, treefmt, git-hooks"
    echo "  android profile: devenv --profile android shell"
  '';

  enterTest = ''
    if [ -f "$DEVENV_ROOT/server/go.mod" ]; then
      (cd "$DEVENV_ROOT/server" && go test ./...)
    fi
  '';
}
