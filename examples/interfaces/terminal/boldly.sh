#!/bin/sh
# Boldly at a terminal, in shell: curl asks, jq reads the answers. A keyboard is the one
# thing a terminal has that the other devices don't, so this is where a row of actions is
# typed and saved as a new one, which every other interface then offers like any other.
#
#	boldly.sh list                     every action, and whether it reads or acts
#	boldly.sh look plant.list          a read, as rows with the acts on each
#	boldly.sh open water-dry           what it is made of, as one line
#	boldly.sh try water-dry            what it would do, held back
#	boldly.sh run water-dry            do it
#	boldly.sh save TITLE 'LINE'        keep a row of actions as a new one
#
# BOLDLY_URL says where boldly serve answers.
set -eu
url=${BOLDLY_URL:-http://127.0.0.1:8787}
tab=$(printf '\t')
post() { curl -fsS -X POST -H 'Content-Type: application/json' -d "$2" "$url$1"; }
case "${1:-}" in
list) curl -fsS "$url/actions" | jq -r '.[] | [.name, .tier, .title] | @tsv' | column -t -s "$tab" ;;
look) post "/actions/$2/look" "${3:-}" | jq -r '.list.items[] | [(if .state == "warn" or .state == "crit" then "!" else " " end), .label, .sub // "", .value // "", ([.actions[]?.label] | join(" "))] | @tsv' | column -t -s "$tab" ;;
open) curl -fsS "$url/actions/$2" | jq -r '.says // "\(.name): a plugin verb"' ;;
try) post "/actions/$2/try" "${3:-}" | jq -r 'if (.held // []) == [] then "nothing to hold back: it only reads" else .held[] | "would  \(.verb) \(.params | to_entries | map("\(.key): \(.value)") | join(" "))" end' ;;
run) post "/actions/$2/run" "${3:-}" >/dev/null && echo done ;;
save) post /actions "$(jq -n --arg t "$2" --arg l "$3" '{title: $t, line: $l}')" | jq -r '"saved \(.name): \(.says)"' ;;
*) sed -n 's/^#\t//p' "$0" >&2; exit 2 ;;
esac
