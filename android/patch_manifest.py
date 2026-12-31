import struct, sys, zipfile
src, dst = sys.argv[1:]
FROM, TO = 0x01010118, 0x01010599
z = zipfile.ZipFile(src); out = zipfile.ZipFile(dst, "w")
for i in z.infolist():
    b = z.read(i)
    if i.filename == "AndroidManifest.xml":
        b = bytearray(b); at = 8
        while at < len(b):
            kind, head, size = struct.unpack_from("<HHI", b, at)
            if kind == 0x0180:
                ids = [struct.unpack_from("<I", b, o)[0] for o in range(at + head, at + size, 4)]
                assert ids.count(FROM) == 1 and max(ids) < TO, [hex(x) for x in ids]
                struct.pack_into("<I", b, at + head + 4 * ids.index(FROM), TO)
                break
            at += size
        else:
            sys.exit("no resource map")
        b = bytes(b)
    out.writestr(i, b, compress_type=i.compress_type)
out.close()
