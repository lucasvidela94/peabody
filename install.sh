#!/bin/sh
# peabody installer: download the latest release, verify it and install the skill.
set -eu

repo="lucasvidela94/peabody"
bin="peabody"
dir="${PEABODY_INSTALL_DIR:-$HOME/.local/bin}"
version=""
setup=1

usage() {
	cat <<EOF
usage: install.sh [--dir DIR] [--version TAG] [--no-setup]

  --dir DIR        install the binary in DIR (default: ~/.local/bin)
  --version TAG    install a specific release (default: the latest)
  --no-setup       skip installing the skill into the agents found in \$HOME
EOF
}

while [ $# -gt 0 ]; do
	case "$1" in
	--dir)
		[ $# -ge 2 ] || { echo "install.sh: --dir needs a value" >&2; exit 2; }
		dir="$2"
		shift 2
		;;
	--dir=*) dir="${1#--dir=}"; shift ;;
	--version)
		[ $# -ge 2 ] || { echo "install.sh: --version needs a value" >&2; exit 2; }
		version="$2"
		shift 2
		;;
	--version=*) version="${1#--version=}"; shift ;;
	--no-setup) setup=0; shift ;;
	-h | --help) usage; exit 0 ;;
	*)
		echo "install.sh: unknown option $1" >&2
		usage >&2
		exit 2
		;;
	esac
done

case "$(uname -s)" in
Linux) os=linux ;;
Darwin) os=darwin ;;
*)
	echo "install.sh: unsupported OS $(uname -s) (linux and macOS only)" >&2
	exit 1
	;;
esac

case "$(uname -m)" in
x86_64 | amd64) arch=amd64 ;;
arm64 | aarch64) arch=arm64 ;;
*)
	echo "install.sh: unsupported architecture $(uname -m)" >&2
	exit 1
	;;
esac

if [ -z "$version" ]; then
	url=$(curl -fsSLI -o /dev/null -w '%{url_effective}' "https://github.com/$repo/releases/latest") || {
		echo "install.sh: cannot reach github.com/$repo" >&2
		exit 1
	}
	version=${url##*/}
	case "$version" in
	v[0-9]*.[0-9]*.[0-9]*) ;;
	*)
		echo "install.sh: no release found (got $url)" >&2
		exit 1
		;;
	esac
fi

case "$version" in
v*) ;;
*) version="v$version" ;;
esac

if ! printf '%s\n' "$version" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+$'; then
	echo "install.sh: version must be a release tag like v0.2.1" >&2
	exit 2
fi

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT INT TERM

asset="${bin}_${version}_${os}_${arch}.tar.gz"
base="https://github.com/$repo/releases/download/$version"

if ! curl -fsSL "$base/$asset" -o "$tmp/$asset"; then
	echo "install.sh: $version has no $asset" >&2
	exit 1
fi
curl -fsSL "$base/checksums.txt" -o "$tmp/checksums.txt" || {
	echo "install.sh: $version has no checksums.txt" >&2
	exit 1
}

expected=$(awk -v f="$asset" '$2 == f { print $1 }' "$tmp/checksums.txt")
if [ -z "$expected" ]; then
	echo "install.sh: $asset is not in checksums.txt" >&2
	exit 1
fi
if command -v sha256sum >/dev/null 2>&1; then
	actual=$(sha256sum "$tmp/$asset" | awk '{ print $1 }')
else
	actual=$(shasum -a 256 "$tmp/$asset" | awk '{ print $1 }')
fi
if [ "$actual" != "$expected" ]; then
	echo "install.sh: checksum mismatch for $asset" >&2
	exit 1
fi

tar -xzf "$tmp/$asset" -C "$tmp"
mkdir -p "$dir"
if command -v install >/dev/null 2>&1; then
	install -m 0755 "$tmp/$bin" "$dir/$bin"
else
	cp "$tmp/$bin" "$dir/$bin"
	chmod 0755 "$dir/$bin"
fi

case ":$PATH:" in
*":$dir:"*) ;;
*)
	echo
	echo "$dir is not in your PATH. Add this line to your shell profile:"
	echo "  export PATH=\"$dir:\$PATH\""
	;;
esac

if [ "$setup" = 1 ]; then
	"$dir/$bin" setup --write || echo "install.sh: skill not installed (no agent found in \$HOME)" >&2
fi

echo
echo "$bin $version installed in $dir"
