#!/usr/bin/env bash
set -euo pipefail

cd -- "$(dirname -- "${BASH_SOURCE[0]}")"
readonly extension=gh-rulesets-tui
readonly installed="${XDG_DATA_HOME:-${HOME}/.local/share}/gh/extensions/${extension}"

for tool in make go gh; do
	if ! command -v "${tool}" >/dev/null; then
		printf 'Install %s before running this installer.\n' "${tool}" >&2
		exit 1
	fi
done

if [[ ${PWD##*/} != "${extension}" ]]; then
	printf 'GitHub CLI expects the checkout directory to be named %s.\n' "${extension}" >&2
	exit 1
fi
if [[ (-e ${installed} || -L ${installed}) && ! ${installed} -ef . ]]; then
	printf 'An extension already exists at %s. It was left unchanged.\n' "${installed}" >&2
	exit 1
fi

make build
if [[ ! ${installed} -ef . ]]; then
	gh extension install .
fi
printf 'Run gh rulesets-tui --demo to try the extension offline.\n'
