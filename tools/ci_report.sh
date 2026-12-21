# Sourced by the CI scripts: on failure, show the failing command and the end of
# stderr as a public annotation on the run page (full logs need a GitHub login).
CI_STDERR=$(mktemp)
exec 2> >(tee "$CI_STDERR" >&2)
ci_failed() {
 sleep 1
 printf '\n::error title=%s line %s::%s%%0A%s\n' "${0##*/}" "$1" "$2" "$(tail -c 1500 "$CI_STDERR" | sed 's/%/%25/g;s/\r//g' | awk '{printf "%s%%0A",$0}')"
}
trap 'ci_failed "$LINENO" "$BASH_COMMAND"' ERR
