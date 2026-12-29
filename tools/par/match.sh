#!/usr/bin/env bash
# Match par quatre entre le rules.yaml courant et celui d'une autre révision :
# chaque donne est jouée à deux tables, et le bilan en IMP dit laquelle des deux
# versions bat l'autre (voir README.md).
#
#   tools/par/match.sh [révision git] [système]     # défaut : main sef
#
# PAR_MATCH_OUT=<fichier> écrit en plus les donnes enchéries autrement.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
ref="${1:-main}"
system="${2:-sef}"

# go test s'exécute dans engine/ : un chemin relatif y serait mal compris.
case "${PAR_MATCH_OUT:-}" in
    "" | /*) ;;
    *) export PAR_MATCH_OUT="$PWD/$PAR_MATCH_OUT" ;;
esac

old="$(mktemp)"
trap 'rm -f "$old"' EXIT
git -C "$root" show "$ref:cli/systems/$system/rules.yaml" >"$old"

cd "$root"
PAR_MATCH_RULES="$old" go test -run "TestParMatch/^$system\$" -count=1 -v ./engine
