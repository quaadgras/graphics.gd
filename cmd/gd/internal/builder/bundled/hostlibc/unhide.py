"""unhide.py runtime.o object...

Makes the symbols of runtime.o that one of the objects also defines visible, so
that linking it does not hide theirs. See build_musl.sh.
"""
import struct, sys


def symbols(data):
    """yields the offset, name, st_other and section of the globals of an ELF64 object."""
    (at,) = struct.unpack_from("<Q", data, 40)
    size, count = struct.unpack_from("<HH", data, 58)
    sections = [struct.unpack_from("<IIQQQQIIQQ", data, at + i * size) for i in range(count)]
    for s in sections:
        if s[1] != 2:  # SHT_SYMTAB
            continue
        names = sections[s[6]][4]
        for offset in range(s[4] + s[7] * 24, s[4] + s[5], 24):
            name, _, other, section = struct.unpack_from("<IBBH", data, offset)
            start = names + name
            yield offset, bytes(data[start : data.index(0, start)]), other, section


visible = set()
for path in sys.argv[2:]:
    with open(path, "rb") as f:
        visible |= {name for _, name, other, section in symbols(f.read()) if section and other & 3 == 0}
with open(sys.argv[1], "r+b") as f:
    data = bytearray(f.read())
    for offset, name, other, section in list(symbols(data)):
        if section and name in visible:
            data[offset + 5] = other & ~3
    f.seek(0)
    f.write(data)
