pkgs:
let
  # `slint-lsp format --inline` rewrites every file even when unchanged; write only when different.
  slintFormat = pkgs.writeShellApplication {
    name = "slint-format";
    runtimeInputs = [
      pkgs.coreutils
      pkgs.diffutils
      pkgs.slint-lsp
    ];
    text = ''
      formatted=$(mktemp)
      trap 'rm -f "$formatted"' EXIT
      for file in "$@"; do
        slint-lsp format "$file" >"$formatted"
        cmp --quiet "$formatted" "$file" || cat "$formatted" >"$file"
      done
    '';
  };
in
pkgs.treefmt.withConfig {
  runtimeInputs = with pkgs; [
    nixfmt
    ruff
    rustfmt
    slintFormat
  ];
  settings = {
    tree-root-file = "flake.nix";
    formatter = {
      nixfmt = {
        command = "nixfmt";
        includes = [ "*.nix" ];
      };
      ruff-check = {
        command = "ruff";
        options = [
          "check"
          "--fix"
        ];
        includes = [ "*.py" ];
        priority = 1;
      };
      ruff-format = {
        command = "ruff";
        options = [ "format" ];
        includes = [ "*.py" ];
        priority = 2;
      };
      rustfmt = {
        command = "rustfmt";
        options = [
          "--edition"
          "2024"
        ];
        includes = [ "*.rs" ];
      };
      slint = {
        command = "slint-format";
        includes = [ "*.slint" ];
      };
    };
  };
}
