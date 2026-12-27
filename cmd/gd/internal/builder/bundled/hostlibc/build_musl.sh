#!/bin/sh
# Builds the musl that a Linux program falls back to: libc.amd64.so and
# libc.arm64.so, from musl's release and the fixes in patches/, which are
# musl's own, from after it (by way of Alpine's aports), but for no-brk.patch:
# that is ours, for when the host's libc runs beside it (startup/internal/dlopen).
#
#	ZIG=~/gd/bin/zig ./build_musl.sh [musl-1.2.6.tar.gz]
#
# When a new musl is out: update the version and checksum, and drop the patches
# that it has. zig's own copy of musl does not have the dynamic loader.
set -eu
version=1.2.6
sha256=d585fd3b613c66151fc3249e8ed44f77020cb5e6c1e635a616d3f9f82460512a
zig=${ZIG:-zig}
lib=$("$zig" env | sed -n 's/.*lib_dir = "\(.*\)".*/\1/p')
here=$(cd "$(dirname "$0")" && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
if [ $# -gt 0 ]; then
	cp "$1" "$work/musl.tar.gz"
else
	curl -fsSL -o "$work/musl.tar.gz" "https://musl.libc.org/releases/musl-$version.tar.gz"
fi
echo "$sha256  $work/musl.tar.gz" | sha256sum -c -
for target in amd64:x86_64 arm64:aarch64; do
	arch=${target#*:}
	mkdir "$work/$arch"
	tar xzf "$work/musl.tar.gz" -C "$work/$arch" --strip-components=1
	(
		cd "$work/$arch"
		for patch in "$here"/patches/*.patch; do patch -sp1 <"$patch"; done
		CC="$zig cc -target $arch-linux-musl" AR="$zig ar" RANLIB="$zig ranlib" CFLAGS="-Os -g0" \
			./configure --target="$arch-linux-musl" --disable-static --prefix=/usr --syslibdir=/lib
		make -j"$(nproc)" lib/libc.so
		# That is every object, and a libc.so that is of no use: zig links
		# its own memcpy, strlen, sin and others in, which are hidden, and
		# a symbol is as visible as the least visible of its definitions. So
		# it is linked again, with a compiler runtime that hides none of
		# what musl has, and with the dynamic.list that zig cc refuses.
		"$zig" build-obj -target "$arch-linux-musl" -O ReleaseSmall -fPIC -ffunction-sections -fstrip \
			-fno-stack-check -fno-stack-protector --name runtime -femit-bin=runtime.o "$lib/compiler_rt.zig"
		python3 -I "$here/unhide.py" runtime.o $(find obj/src obj/ldso -name '*.lo')
		"$zig" ld.lld -shared -s -o libc.so -e _dlstart --gc-sections --sort-section=alignment --hash-style=both \
			-z max-page-size=65536 -z noexecstack --no-undefined --dynamic-list=dynamic.list \
			$(find obj/src obj/ldso -name '*.lo' | sort) runtime.o
	) >"$work/$arch.log" 2>&1 || { tail -n 20 "$work/$arch.log"; exit 1; }
	cp "$work/$arch/libc.so" "$here/libc.${target%:*}.so"
	chmod 644 "$here/libc.${target%:*}.so"
done
cp "$work/x86_64/COPYRIGHT" "$here/COPYRIGHT.musl"
ls -l "$here"/libc.*.so
