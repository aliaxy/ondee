{ ... }:
{
  tasks = {
    "server:build" = {
      description = "Build the ondee server for the host OS";
      exec = ''
        mkdir -p "$DEVENV_ROOT/dist"
        (cd "$DEVENV_ROOT/server" && go build -trimpath -ldflags="-s -w" -o "$DEVENV_ROOT/dist/ondee" ./cmd/ondee)
      '';
      execIfModified = [
        "server/go.mod"
        "server/go.sum"
        "server/cmd"
        "server/internal"
        "server/web"
      ];
      showOutput = true;
    };

    "server:build:windows" = {
      description = "Cross-compile the ondee server for Windows amd64 (GUI subsystem, no console window)";
      exec = ''
        mkdir -p "$DEVENV_ROOT/dist"
        (cd "$DEVENV_ROOT/server" && GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -H=windowsgui" -o "$DEVENV_ROOT/dist/ondee-windows-amd64.exe" ./cmd/ondee)
      '';
      execIfModified = [
        "server/go.mod"
        "server/go.sum"
        "server/cmd"
        "server/internal"
        "server/web"
      ];
      showOutput = true;
    };

    "server:build:windows:console" = {
      description = "Cross-compile the ondee server for Windows amd64 with console stdout/stderr attached (debug)";
      exec = ''
        mkdir -p "$DEVENV_ROOT/dist"
        (cd "$DEVENV_ROOT/server" && GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o "$DEVENV_ROOT/dist/ondee-windows-amd64-console.exe" ./cmd/ondee)
      '';
      execIfModified = [
        "server/go.mod"
        "server/go.sum"
        "server/cmd"
        "server/internal"
        "server/web"
      ];
      showOutput = true;
    };

    "server:test" = {
      description = "Run Go server unit tests";
      exec = ''
        (cd "$DEVENV_ROOT/server" && go test -race ./...)
      '';
      showOutput = true;
    };
  };
}
